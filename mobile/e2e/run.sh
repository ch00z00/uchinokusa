#!/usr/bin/env bash
# アプリの E2E テスト（タスク 20.2）。Maestro で、2台の iOS シミュレーターのアプリを動かす。
#
#   1台目（オーナー）：サインイン → 世帯の作成 → 植物の登録 → 植え替えの提案 → 水やりの追加 → 完了・取り消し → 理由つきでスキップ
#   （API）          ：スキップした植物が、明日の「今日やること」に出る
#   2台目（家族）    ：招待コードで参加 → 水やりを完了
#   1台目（オーナー）：家族が完了した水やりが、開いたままの画面から消える（リアルタイム）
#   天気（weather-advice 7.1。サーバーは偽物の天気の提供元を使う）：
#   （API）          ：屋外の置き場所に Olive（水やりつき）を置き、Pothos も移す
#   1台目（オーナー）：ホームの案内から市区町村に「あつい市」→ 天気のカードと暑さの提案 → Pothos の提案を見送る
#   2台目（家族）    ：天気のカードと Olive の提案が見え、見送った提案は出ない
#   1台目 → 2台目    ：ふつうの市区町村にすると提案が消える／市区町村を消すと天気のカードが消える
#   1台目 → 2台目    ：天気の提供元が使えない地域でも、今日やること一覧と記録と同期が使える
#
# 使い方（リポジトリのどこからでも）：
#   mobile/e2e/run.sh            ビルド済みのアプリ（Release）を使う
#   mobile/e2e/run.sh --build    アプリを Release でビルドしてから動かす（初回・アプリを変えたとき）
#
# 必要なもの：Docker（PostgreSQL と Auth Emulator）、Go、Xcode、Java 17、Maestro（README の「E2E テスト」）
# 開発用のサーバー（8080）は止めておく。アプリ（.env の EXPO_PUBLIC_API_BASE_URL）は localhost:8080 を呼ぶため、
# ここで E2E 専用のデータベースにつないだサーバーを 8080 で起動する。開発用のデータベースには触らない。
set -euo pipefail

E2E_DIR="$(cd "$(dirname "$0")" && pwd)"
MOBILE_DIR="$(dirname "$E2E_DIR")"
ROOT_DIR="$(dirname "$MOBILE_DIR")"
WORK_DIR="$(mktemp -d)"

OWNER_DEVICE_NAME="${E2E_OWNER_DEVICE:-iPhone 17}"
MEMBER_DEVICE_NAME="${E2E_MEMBER_DEVICE:-iPhone 17 Pro}"
BUNDLE_ID=app.uchinokusa
DB_NAME=uchinokusa_e2e
PORT=8080
export JAVA_HOME="${JAVA_HOME:-/opt/homebrew/opt/openjdk@17}"
MAESTRO="${MAESTRO:-$(command -v maestro || echo "$HOME/.maestro/bin/maestro")}"

log() { printf '\n== %s\n' "$*"; }
fail() { printf '\nE2E 失敗：%s\n' "$*" >&2; exit 1; }

SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ]; then kill "$SERVER_PID" 2>/dev/null || true; fi
  rm -rf "$WORK_DIR"
}
trap cleanup EXIT

udid_of() {
  xcrun simctl list devices available -j | python3 -I -c '
import json, sys
name = sys.argv[1]
for runtime, devices in json.load(sys.stdin)["devices"].items():
    for d in devices:
        if d["name"] == name and "iOS" in runtime:
            print(d["udid"]); sys.exit(0)
sys.exit(1)' "$1" || fail "シミュレーター「$1」が見つかりません（E2E_OWNER_DEVICE・E2E_MEMBER_DEVICE で名前を変えられます）"
}

[ -x "$MAESTRO" ] || fail "Maestro が見つかりません"
if lsof -iTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; then
  fail "ポート ${PORT} を使っているプロセスがあります。開発用のサーバーを止めてから動かしてください"
fi

OWNER_UDID="$(udid_of "$OWNER_DEVICE_NAME")"
MEMBER_UDID="$(udid_of "$MEMBER_DEVICE_NAME")"

log "PostgreSQL と Auth Emulator を起動する"
cd "$ROOT_DIR"
docker compose up -d postgres firebase-auth >/dev/null
for _ in $(seq 1 30); do
  if docker compose exec -T postgres pg_isready -U uchinokusa >/dev/null 2>&1 &&
    curl -s -o /dev/null http://localhost:9099/; then break; fi
  sleep 2
done

log "E2E 専用のデータベース（${DB_NAME}）を作り直す"
docker compose exec -T postgres psql -q -U uchinokusa -d postgres \
  -c "DROP DATABASE IF EXISTS $DB_NAME" -c "CREATE DATABASE $DB_NAME" >/dev/null

log "サーバーをビルドして起動する"
(cd server && go build -o "$WORK_DIR/server" ./cmd/uchinokusa)
export DATABASE_URL="postgres://uchinokusa:uchinokusa@localhost:54320/$DB_NAME?sslmode=disable"
export FIREBASE_PROJECT_ID=demo-uchinokusa FIREBASE_AUTH_EMULATOR_HOST=localhost:9099
export INVITE_BASE_URL="http://localhost:$PORT" PORT LOG_LEVEL=warn
# 天気は外部の API を呼ばず、決まった位置と予報を返す偽物の提供元を使う（HANDOFF.md の「E2E 用の偽物の天気の提供元」）
export WEATHER_PROVIDER=fake
"$WORK_DIR/server" migrate >/dev/null
"$WORK_DIR/server" seed >/dev/null
"$WORK_DIR/server" serve >"$WORK_DIR/server.log" 2>&1 &
SERVER_PID=$!
for _ in $(seq 1 30); do
  curl -s -o /dev/null "http://localhost:$PORT/healthz" && break
  sleep 1
done
curl -s -o /dev/null "http://localhost:$PORT/healthz" || { cat "$WORK_DIR/server.log"; fail "サーバーが起動しません"; }

log "シミュレーター（${OWNER_DEVICE_NAME}・${MEMBER_DEVICE_NAME}）を起動する"
xcrun simctl boot "$OWNER_UDID" 2>/dev/null || true
xcrun simctl boot "$MEMBER_UDID" 2>/dev/null || true

if [ "${1:-}" = "--build" ]; then
  log "アプリを Release でビルドする（JS を埋め込むので Metro は要らない）"
  (cd "$MOBILE_DIR" && npx expo run:ios --configuration Release --device "$OWNER_UDID" --no-bundler)
fi
APP_PATH="$(ls -dt "$HOME"/Library/Developer/Xcode/DerivedData/uchinokusa-*/Build/Products/Release-iphonesimulator/uchinokusa.app 2>/dev/null | head -1 || true)"
[ -n "$APP_PATH" ] || fail "Release のアプリがありません。--build をつけて動かしてください"
log "アプリを入れる（${APP_PATH}）"
xcrun simctl install "$OWNER_UDID" "$APP_PATH"
xcrun simctl install "$MEMBER_UDID" "$APP_PATH"

maestro_test() {
  local udid="$1"; shift
  "$MAESTRO" --device "$udid" test "$@"
}

log "1台目（オーナー）：世帯と植物を用意し、完了・取り消し・スキップ"
maestro_test "$OWNER_UDID" "$E2E_DIR/flows/1-owner-setup.yaml"

log "API：スキップした Pothos は、今日はなく、明日に出る"
today="$(node "$E2E_DIR/api.mjs" today-plants google 0)"
tomorrow="$(node "$E2E_DIR/api.mjs" today-plants google 1)"
if grep -qx Pothos <<<"$today"; then fail "スキップした Pothos が今日に残っています"; fi
grep -qx Pothos <<<"$tomorrow" || fail "スキップした Pothos が明日に出ません（明日：${tomorrow}）"

log "2台目（家族）：招待コードで参加し、水やりを完了"
code="$(node "$E2E_DIR/api.mjs" invite-code google)"
maestro_test "$MEMBER_UDID" -e CODE="$code" "$E2E_DIR/flows/2-member-join.yaml"

log "1台目（オーナー）：家族の完了が、開いたままの画面に届く"
maestro_test "$OWNER_UDID" "$E2E_DIR/flows/3-owner-sees-update.yaml"

log "API：天気の助言の下準備（屋外の置き場所に Olive を置き、Pothos も移す）"
node "$E2E_DIR/api.mjs" weather-setup google

log "1台目（オーナー）：市区町村に「あつい市」を入れ、天気と暑さの提案を見る。Pothos の提案を見送る"
maestro_test "$OWNER_UDID" "$E2E_DIR/flows/4-owner-weather.yaml"

log "2台目（家族）：天気と Olive の提案が見え、見送った提案は出ない"
maestro_test "$MEMBER_UDID" "$E2E_DIR/flows/5-member-sees-advice.yaml"

log "1台目（オーナー）：ふつうの市区町村に変えると、暑さの提案が撤回される"
maestro_test "$OWNER_UDID" "$E2E_DIR/flows/6-owner-normal-city.yaml"

log "2台目（家族）：開いたままの画面から、撤回された提案が消える"
maestro_test "$MEMBER_UDID" "$E2E_DIR/flows/7-member-advice-retracted.yaml"

log "1台目（オーナー）：市区町村を消すと、天気のカードが消える"
maestro_test "$OWNER_UDID" "$E2E_DIR/flows/8-owner-clear-city.yaml"

log "2台目（家族）：開いたままの画面から、天気のカードが消える"
maestro_test "$MEMBER_UDID" "$E2E_DIR/flows/9-member-weather-gone.yaml"

log "1台目（オーナー）：天気の提供元が使えない地域でも、今日やること一覧が出て記録できる"
maestro_test "$OWNER_UDID" "$E2E_DIR/flows/10-owner-provider-down.yaml"

log "2台目（家族）：天気が使えないあいだも、オーナーの記録が届く"
maestro_test "$MEMBER_UDID" "$E2E_DIR/flows/11-member-sees-sync.yaml"

log "E2E 成功"
