# uchinokusa API サーバー

## ローカルでの起動
```sh
# リポジトリのルートで、PostgreSQL と Firebase Auth Emulator を起動する
docker compose up -d

# server/ で、環境変数を用意し、マイグレーションを適用してからサーバーを起動する
cp .env.example .env
set -a; source .env; set +a
go run ./cmd/uchinokusa migrate
go run ./cmd/uchinokusa seed
go run ./cmd/uchinokusa serve

curl -i http://localhost:8080/healthz

# Emulator でユーザーを作って ID トークンを取り、API を呼ぶ（API キーは任意の値でよい）
TOKEN=$(curl -s -X POST "http://localhost:9099/identitytoolkit.googleapis.com/v1/accounts:signUp?key=fake" \
  -H 'Content-Type: application/json' \
  -d '{"email":"dev@example.com","password":"password","displayName":"開発者","returnSecureToken":true}' | jq -r .idToken)
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/v1/me
```

## サブコマンド
| コマンド | 内容 |
|---|---|
| `serve` | API サーバーを起動する。SIGINT / SIGTERM を受けると、処理中のリクエストを待ってから停止する |
| `migrate` | まだ適用していないマイグレーションをすべて適用する（適用済みなら何もしない） |
| `seed` | 植物マスタの初期データ（`db/seeds/species.yaml`）を検証してから投入する。何度実行しても同じ結果になる |

## 環境変数
| 名前 | 必須 | 初期値 | 内容 |
|---|---|---|---|
| `DATABASE_URL` | ○ | — | PostgreSQL の接続先 |
| `PORT` | | `8080` | 待ち受けるポート（Cloud Run が値を渡す） |
| `LOG_LEVEL` | | `info` | `debug` / `info` / `warn` / `error` |
| `FIREBASE_PROJECT_ID` | | — | Firebase のプロジェクト ID（ローカルは `demo-uchinokusa`） |
| `FIREBASE_AUTH_EMULATOR_HOST` | | — | 設定すると、Firebase Admin SDK が Emulator に接続する |
| `GOOGLE_APPLICATION_CREDENTIALS` | | — | サービスアカウントの鍵ファイル（Cloud Run では不要） |
| `ALLOWED_ORIGINS` | | — | ブラウザからの呼び出し（CORS）を許可するオリジン（カンマ区切り、完全一致）。ローカルは Expo の web の `http://localhost:8081`。本番は空にする |
| `INVITE_BASE_URL` | `serve` のみ ○ | — | 招待リンクのドメイン（例：`https://invite.example.com`）。招待の URL は `<この値>/i/<トークン>` になる |
| `JOB_AUDIENCE` | | — | Cloud Scheduler がジョブ（`POST /internal/jobs/{name}`）を呼ぶときの OIDC トークンの宛先（例：`https://api.example.com`）。Cloud Scheduler のジョブの「対象」にも同じ値を設定する |
| `JOB_SERVICE_ACCOUNT` | `JOB_AUDIENCE` があれば ○ | — | ジョブを呼んでよいサービスアカウントのメールアドレス。2つとも未設定なら、ジョブのエンドポイントは登録しない |
| `APPLE_TEAM_ID`・`APPLE_KEY_ID`・`APPLE_CLIENT_ID`・`APPLE_PRIVATE_KEY` | どれかがあれば4つとも ○ | — | Sign in with Apple のトークンの失効（アカウントの削除）に使う。チームの ID・鍵の ID・アプリの Bundle ID・鍵（.p8）の中身。4つとも未設定なら、Apple でサインインしたユーザーはアカウントを削除できない |
| `WEATHER_PROVIDER` | | `open-meteo` | 天気の提供元。`open-meteo` は Open-Meteo の API を呼ぶ（キーは不要）。`fake` は外部を呼ばずに、決まった位置（東京）と穏やかな晴れの予報を返す（ローカルの開発と E2E テスト）。`fake` では、市区町村が「みつからない市」なら位置が見つからない、「つながらない市」なら問い合わせられない、として扱う |

## API 定義からのコードの生成
API 定義は `api/openapi.yaml` が唯一の正である（`docs/decisions/0001`）。定義を変えたら、リポジトリのルートで生成し直す。
```sh
make gen-api     # サーバー（internal/adapter/httpapi/oapi/oapi.gen.go）とアプリの型を生成する
make check-gen   # 生成したファイルが定義と一致しているかを確かめる
```
- 生成ツール（oapi-codegen）は `go.mod` の `tool` で管理しているため、別途インストールは要らない
- エラーは `internal/domain` のエラーを返せば、`internal/adapter/httpapi/errors.go` で HTTP のステータスと `code` に変換される

## データベース
- マイグレーション：`db/migrations/`（goose の SQL ファイル）。ファイルはバイナリに埋め込まれる（`db/db.go`）
- クエリ：`db/queries/`（sqlc の SQL ファイル）。変えたら、リポジトリのルートで `make gen-db` を実行する
  - 生成先：`internal/adapter/postgres/sqlcgen/`（手で編集しない）
  - sqlc は `go.mod` の `tool` で管理している。初回の `make gen-db` は、sqlc のビルドに1分ほどかかる
- 世帯の配下のテーブルは、親への外部キーを `(id, household_id)` の組で張っている。別の世帯のデータを参照する行は、DB が拒否する

## テスト
```sh
go test -race ./...         # 結合テストを含む（Docker が必要）
go test -race -short ./...  # 結合テストを飛ばす
```
- 結合テストは、`internal/adapter/postgres/pgtest` が testcontainers で PostgreSQL を、`internal/adapter/firebase/fbtest` が Firebase Auth Emulator を起動する。Emulator のイメージは初回だけビルドに1分ほどかかる
- PostgreSQL はテストごとに、マイグレーション済みのテンプレートから新しいデータベースを複製するため、並行に実行できる
