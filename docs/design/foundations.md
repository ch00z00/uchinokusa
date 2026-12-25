# デザインの土台（トークン・アイコン・部品の基準）

- 状態：**案**（Figma での確認と、デザイナーの調整を経て確定する）
- 更新日：2026-11-01
- Figma のファイル：（作成したら URL を書く）
- 関連：`docs/design/decisions/0001`（UI の2つの層）、`docs/design/decisions/0002`（アイコン）、`docs/design/decisions/0003`（Figma の使い方）、`docs/design/screen-inventory.md`（5章 共通コンポーネント）、`.kiro/steering/design.md`

この文書の値は、**Figma の変数とコードのテーマの両方の元（正）** になる。Figma で値を変えたら、この文書を直してからコードに反映する。

## 0. 方向性
| 項目 | 決めたこと |
|---|---|
| トーン | **アースカラー**：テラコッタ（鉢の色）をアクセントに、ベージュの背景、こげ茶の文字。温かく落ち着いた、インテリアになじむ雰囲気 |
| ダークモード | **MVP から対応**。すべての色のトークンに、ライトとダークの2つの値を持たせる |
| 書体 | OS の標準の書体（iOS は SF Pro とヒラギノ、Android は Roboto と Noto Sans JP）。OS の層との一貫性と、Dynamic Type への追従のため |
| アイコン | 一般的なものは OS のシンボル、固有の概念はオリジナル（0002） |

---

## 1. 色

### 1.1 役割の色（セマンティック）

コントラスト比は WCAG の基準で計算した値（背景 `bg/base` に対して）。本文の文字は 4.5 以上を目安にする。

| トークン | 用途 | ライト | ダーク | 比（ライト / ダーク） |
|---|---|---|---|---|
| `color/bg/base` | 画面の背景 | `#F6F1EA` | `#1C1815` | — |
| `color/bg/surface` | カード・一覧の項目の背景 | `#FFFDF9` | `#262019` | — |
| `color/bg/subtle` | 入力欄・グループの背景、選択中の項目 | `#EFE7DC` | `#2F2821` | — |
| `color/border/subtle` | 区切り線、カードの枠 | `#E3D9CC` | `#3D342C` | — |
| `color/text/primary` | 本文・見出し | `#2B2420` | `#F3ECE4` | 13.6 / 15.1 |
| `color/text/secondary` | 補足（置き場所、日付など） | `#6B5E55` | `#BFB2A6` | 5.6 / 8.5 |
| `color/text/tertiary` | 入力欄のプレースホルダー、無効の文字 | `#8F8174` | `#958879` | 3.4 / 5.1 |
| `color/accent` | 主なボタン、選択中のタブ、リンク | `#AE4F2C` | `#E8875F` | 4.7 / 6.8 |
| `color/on-accent` | アクセントの上の文字 | `#FFFFFF` | `#1C1815` | 5.3 / 6.8 |
| `color/accent/subtle` | アクセントの薄い背景（バッジなど） | `#F3DED3` | `#3E2A20` | — |
| `color/danger` | 取り消せない操作だけ（削除・退出） | `#A8231C` | `#F2786F` | 6.4 / 6.5 |
| `color/success` | 成功の表示（参加しました、など。多用しない） | `#3F7449` | `#86BE91` | 4.9 / 8.2 |
| `color/status/overdue` | 期限切れの表示（「2日過ぎ」） | = `color/accent` | = `color/accent` | — |
| `color/qr/foreground` | QR コードの模様 | `#2B2420` | `#2B2420`（ライトと同じ） | — |
| `color/qr/background` | QR コードの地（周りの余白を含む） | `#FFFDF9` | `#FFFDF9`（ライトと同じ） | — |

- **期限切れはアクセントの色で示す**：エラーではなく「注意を向けてほしい」状態なので、赤（`danger`）は使わない。
- **アクセントと危険の色が近い**（テラコッタと赤）。削除の確認は OS の標準のアラート（赤い「削除」ボタン）に任せ、アプリの層では赤をほとんど使わないようにして、混同を避ける。
- `text/tertiary` のライトの値は 3.4 で、本文の基準に届かない。プレースホルダーと無効の表示だけに使う。
- **QR コードは、ダークでも明るい地に暗い模様にする**：色を反転した QR を読めないカメラのアプリがあるため。`color/qr/*` だけは、ダークでもライトと同じ値にする（15.2 で追加）。

### 1.2 作業の種類の色

今日やること・植物の詳細・履歴・カレンダーのすべてで使う、もっとも大事な色。**色だけに頼らず、必ずアイコンと組み合わせる**。

| トークン | 作業 | ライト | ダーク | 比（ライト / ダーク） | 意図 |
|---|---|---|---|---|---|
| `color/care/watering` | 水やり | `#3A739C` | `#76AEDA` | 4.5 / 7.4 | くすんだ青（水） |
| `color/care/fertilizing` | 肥料 | `#86650F` | `#D6AE4C` | 4.8 / 8.4 | からし色（栄養・実り） |
| `color/care/repotting` | 植え替え | `#87553A` | `#CC9470` | 5.5 / 6.8 | 土の茶色（アクセントのテラコッタより暗く、赤みを抑える） |
| `color/care/pruning` | 剪定 | `#4A7754` | `#86B791` | 4.6 / 7.7 | セージグリーン（葉） |
| `color/care/other` | その他 | `#73668A` | `#AFA2CA` | 4.7 / 7.4 | くすんだ紫（ほかと被らない） |

- 薄い背景（アイコンの下地、カレンダーの印の背景）が必要なら、`color/care/<種類>/subtle` を、それぞれの色を背景に薄く混ぜた値で追加する（Figma で見ながら決める）。
- 剪定（緑）と成功（緑）が近い。完了の表示に `success` を使わず、作業の種類の色＋チェックの形で示す。

### 1.3 提案の種類の色

| トークン | 提案 | ライト | ダーク | 比（ライト / ダーク） |
|---|---|---|---|---|
| `color/suggestion/do` | おすすめ | = `color/accent` | = `color/accent` | — |
| `color/suggestion/avoid` | 今日は不要（やらない方がよい） | `#646E78` | `#A3ADB7` | 4.6 / 7.7 |
| `color/suggestion/conditional` | 条件つき（もし〜なら） | `#4F5F8A` | `#97A6D0` | 5.6 / 7.3 |

- 「今日は不要」は、**やらないことを落ち着いて伝える** ための灰色。警告の色にしない。

### 1.5 天気の色（weather-advice 6.2。2026-12-16）
今日の天気のカード（WeatherCard）の、アイコンの円の地とシンボルの色、気温の文字の色。アイコンは、天気ごとに円の地を変え、シンボルの部分ごとに色を付ける（SF Symbols の palette。Android は1色目だけ）。快晴は水色の地に黄色の太陽、雨は暗めの青の地に灰色の雲と青い雨（2026-12-16 にユーザーが指示）。

| トークン | 使う所 | ライト | ダーク | 比（ライト / ダーク） |
|---|---|---|---|---|
| `color/weather/clear/bg` | 快晴・晴れ・晴れ時々くもりの円の地 | `#D6EBFA` | `#1E3A52` | — |
| `color/weather/sun` | 太陽 | `#E09400` | `#F5C542` | 2.0 / 7.3（地に対して） |
| `color/weather/cloudy/bg` | くもり・霧の円の地 | `#E4E8EC` | `#2E3338` | — |
| `color/weather/cloud` | 明るい地の雲（くもり・霧・晴れ時々くもり） | `#7D8893` | `#B5BDC6` | 3.6 / 6.7（くもりの地に対して） |
| `color/weather/rain/bg` | 霧雨・雨・にわか雨・雷雨の円の地 | `#3D5F80` | `#24384D` | — |
| `color/weather/rain/cloud` | 雨の地の雲 | `#D5DBE1` | `#D5DBE1` | 4.8 / 8.6 |
| `color/weather/rain/drop` | 雨の粒 | `#9FD3FA` | `#9FD3FA` | 4.2 / 7.5 |
| `color/weather/snow/bg` | 雪・にわか雪の円の地 | `#E3EBF2` | `#2C3640` | — |
| `color/weather/snow/flake` | 雪の結晶 | `#3F7FB8` | `#9FC9EE` | 3.5 / 7.1 |
| `color/weather/bolt` | 雷雨の雷 | `#F5C518` | `#F5C518` | 6.5 / 8.8（雨の地に対して） |
| `color/weather/temp-max` | 最高気温の文字（テラコッタ） | `#B84D28` | `#F59A70` | 5.0 / 7.5 |
| `color/weather/temp-min` | 最低気温の文字（落ち着いた青） | `#426B91` | `#7DB4E3` | 5.5 / 7.3 |
| `color/weather/card/clear` | 天気のカードの地（快晴・晴れ・晴れ時々くもり） | `#E6F2FB` | `#17283A` | 気温 4.5 / 7.0、`text/secondary` 5.5 |
| `color/weather/card/cloudy` | 天気のカードの地（くもり・霧・知らない天気） | `#ECEEF0` | `#24282C` | 気温 4.4 / 6.9 |
| `color/weather/card/rain` | 天気のカードの地（雨・雷雨） | `#E1E8EF` | `#1A2735` | 気温 4.1 / 7.0（大きな文字なので 3:1 で足りる） |
| `color/weather/card/snow` | 天気のカードの地（雪） | `#ECF2F7` | `#212A33` | 気温 4.5 / 6.8 |

- 天気の名前は文字でも出すので、アイコンは飾りとして扱う（太陽と水色の地は、明るさの比は低いが、色相の差で見分けられる）。
- シンボル：雪は雪の結晶（`snowflake`。雲つきの雪は、雨・くもりと紛らわしいため）、雷雨は雷だけ（`bolt.fill`。雲つきの雷は、雷が小さく描かれるため）。円は 72pt（`icon/xl` + `space/lg` × 2）、シンボルは円の半分の 36pt（2026-12-17 にユーザーが指示。天気の名前の文字をなくし、アイコンで天気を伝えるため大きくした。88pt は大きすぎたので小さくした）。
- 気温の文字の比は `bg/surface` に対して。

### 1.4 カレンダーの記録の状態
色ではなく **形** で区別し、色は作業の種類の色を使う。

| 状態 | 形（案） |
|---|---|
| 完了 | 塗りつぶした丸 |
| スキップ | 中が空の丸（枠だけ） |
| 予定 | 点線の丸 |
| メモを書いた日 | 日付の下の小さな線 |

---

## 2. 文字

HIG の文字スタイル（Dynamic Type の「標準」の大きさ）にそろえる。端末の文字の大きさの設定に追従させる。

| トークン | HIG のスタイル | 大きさ / 行の高さ（pt） | 太さ | 用途 |
|---|---|---|---|---|
| `text/large-title` | Large Title | 34 / 41 | Bold | 各タブの画面の大見出し（「今日」） |
| `text/title2` | Title 2 | 22 / 28 | Bold | 植物の詳細の植物名、シートの見出し |
| `text/title3` | Title 3 | 20 / 25 | Semibold | セクションの見出し（置き場所ごとのまとめ） |
| `text/headline` | Headline | 17 / 22 | Semibold | TaskCard の植物名、一覧の項目の名前 |
| `text/body` | Body | 17 / 22 | Regular | 本文、メモ |
| `text/callout` | Callout | 16 / 21 | Regular | 実行条件、提案の理由 |
| `text/subheadline` | Subheadline | 15 / 20 | Regular | 置き場所、予定日などの補足 |
| `text/footnote` | Footnote | 13 / 18 | Regular | 作成者・日時、注記 |
| `text/caption` | Caption 1 | 12 / 16 | Regular / Medium | バッジ、カレンダーの小さな文字 |

- 日本語は英字より詰まって見えるため、本文とメモは行の高さを少し広げる（Figma で `body` を 17 / 26 程度と比べて決める）。
- 11pt 未満の文字は使わない。

---

## 3. 余白・角丸・影・大きさ

| トークン | 値（pt） | 用途 |
|---|---|---|
| `space/2xs` | 2 | アイコンと文字の微調整 |
| `space/xs` | 4 | バッジの内側 |
| `space/sm` | 8 | 同じグループの要素どうし |
| `space/md` | 12 | カードの中の行の間 |
| `space/lg` | 16 | 画面の左右の余白、カードの内側 |
| `space/xl` | 24 | セクションの間 |
| `space/2xl` | 32 | 大きな区切り、空の状態の上下 |

| トークン | 値（pt） | 用途 |
|---|---|---|
| `radius/sm` | 6 | バッジ、小さなボタン |
| `radius/md` | 10 | 入力欄、ボタン |
| `radius/lg` | 14 | カード |
| `radius/xl` | 20 | ホームの先頭の天気のカード（ほかのカードと区別する。2026-12-20） |
| `radius/full` | 999 | 丸いボタン、アバター |

| トークン | 値 | 用途 |
|---|---|---|
| `shadow/card` | なし（`border/subtle` の1pt の枠で区切る） | アースカラーの落ち着いた雰囲気に合わせ、影に頼らない。Figma で比べて必要なら追加する |
| `borderWidth/hairline` | 1pt | カード・一覧の区切り、入力欄の誤りの枠 |
| `borderWidth/thick` | 2pt | 丸い完了のボタン（CompleteButton）の枠（17.2a で追加） |
| `borderWidth/emphasis` | 4pt | 行ごと目立たせるときの左の帯（期限切れのタスクの行。17.4 で追加） |
| `size/tap-min` | 44pt | タップできる領域の最小 |
| `size/icon/xs` | 11pt | カレンダーの日のマスの印（17.3c で追加） |
| `size/icon/sm` | 16pt | バッジの中 |
| `size/icon/md` | 20pt | 一覧の項目、TaskCard |
| `size/icon/lg` | 28pt | 植物の詳細のタスク、空の状態の補助 |
| `size/icon/xl` | 40pt | 植物の一覧のカードの植物のアイコンと次のお手入れの円（19.4 で追加） |

---

## 4. アイコン（0002）

### 4.1 オリジナルで作るアイコン（デザイナーに依頼）

| 優先 | アイコン | 個数 | 内容の案 | 使う場所 |
|---|---|---|---|---|
| **1** | **作業の種類** | 5 × 2 | 水やり（じょうろ）、肥料（肥料の袋、またはアンプル）、植え替え（鉢と、上向きの矢印や土）、剪定（はさみと葉）、その他（葉、または手） | TaskCard、植物の詳細のタスク、履歴、カレンダー、タスクの作成 |
| **1** | **提案の種類** | 3 | おすすめ（芽とキラッとした印）、今日は不要（しずくに斜線、または休む鉢）、条件つき（しずくと「？」、または分かれ道） | TaskCard の提案、植え替えの提案、タスクの作成の注意 |
| **1** | **アプリのアイコン** | 1 | ホーム画面のアイコン。uchinokusa（うちの草）らしさの中心 | ホーム画面、ストア、スプラッシュ |
| 2 | **植物の目印** | 1 | 写真がない代わりに、一覧と詳細で植物を表す汎用のマーク（鉢植えのシルエット） | 植物の一覧、植物の詳細のヘッダー |
| 2 | **空の状態のイラスト** | 4〜5 | 今日の作業がない（ひと休みしている鉢）、植物がまだない、メモがない、はじめての世帯（家と鉢）、通信できない | EmptyState、ErrorState |
| 3 | 置き場所の環境 | 数個 | 室内 / 屋外、窓の向き、遮光（レースカーテン） | 置き場所の作成（フェーズ2の天気の助言でも使う） |

- 「×2」は、**線（通常）と塗り（完了・選択中）** の2種類。カレンダーの完了の表示や、選択中の状態で塗りを使う。
- 優先1のアイコン13個（作業の種類 5 × 2 ＋ 提案の種類 3）とアプリのアイコンがそろえば、主な画面のデザインを確定できる。それまでは SF Symbols の近いもので仮置きする（水やり：`drop`、肥料：`sparkles`、植え替え：`arrow.up.bin`、剪定：`scissors`、その他：`leaf`）。

### 4.2 オリジナルのアイコンの作り方の基準
SF Symbols（Regular）と並べて違和感がないようにする。

| 項目 | 基準 |
|---|---|
| キャンバス | 24 × 24、内側に 2 の余白（描く範囲は 20 × 20） |
| 線 | 太さ 1.75〜2、端と角は丸く（round） |
| 色 | 1色。塗りや線の色は指定せず、コードで色を付ける（SVG では `currentColor`） |
| 種類 | 線（outline）と塗り（fill）の2種類（優先1の作業の種類） |
| 確認する大きさ | 16pt・20pt・28pt で形がつぶれないか |
| 書き出し | SVG を `docs/design/icons/` に置く。名前は `care-watering`、`care-watering-fill`、`suggestion-avoid` のようにする |
| ダークモード | 1色で作るので、色のトークンを替えるだけで対応できる |

### 4.3 OS のシンボルを使うアイコン（対応表）

| 意味 | iOS（SF Symbols） | Android（Material Symbols Rounded） |
|---|---|---|
| 今日（タブ） | `checklist` | `checklist` |
| 植物（タブ） | `leaf` | `potted_plant` |
| 設定 | `gearshape` | `settings` |
| 追加 | `plus` | `add` |
| 検索 | `magnifyingglass` | `search` |
| 共有 | `square.and.arrow.up` | `share` |
| QRコード（表示 / 読み取り） | `qrcode` / `qrcode.viewfinder` | `qr_code` / `qr_code_scanner` |
| 世帯 | `house` | `home` |
| メンバー | `person.2` | `group` |
| 通知 | `bell` | `notifications` |
| カレンダー | `calendar` | `calendar_month` |
| 履歴 | `clock.arrow.circlepath` | `history` |
| メモ | `note.text` | `sticky_note_2` |
| 置き場所 | `mappin.and.ellipse` | `location_on` |
| 園芸店を探す | `map` | `map` |
| 一時停止 / 再開 | `pause.circle` / `play.circle` | `pause_circle` / `play_circle` |
| アーカイブ | `archivebox` | `archive` |
| 削除 | `trash` | `delete` |
| 取り消し | `arrow.uturn.backward` | `undo` |
| その他の操作 | `ellipsis` | `more_horiz` |
| 完了（チェック） | `checkmark` | `check` |
| 閉じる | `xmark` | `close` |
| 注意 | `exclamationmark.triangle` | `warning` |

シンボルの名前は案。実装（タスク 14.1）で、使うライブラリと名前の存在を確認する。

---

## 5. 部品の基準（主なもの）

`screen-inventory.md` の5章の部品のうち、土台の段階で決めておくもの。

| 部品 | 決めておくこと |
|---|---|
| TaskCard | 背景 `bg/surface`、角丸 `radius/lg`、内側 `space/lg`。左に作業の種類のアイコン（`icon/md`、作業の種類の色）、植物名 `headline`、置き場所と予定日 `subheadline`、実行条件 `callout`。右に完了のボタン（44pt 以上、アクセントの色）。状態：通常 / 期限切れ / 今日は不要 / 条件つき / 閲覧者 / 選択モード / 完了直後。17.1 の形：左に CareKindIcon、1行目に植物名と OverdueBadge、2行目に作業の種類の名前・置き場所・予定日（`subheadline`、`text/secondary`）、その下に実行条件。今日は不要は地を `bg/subtle` にし、上に「今日は不要」（`subheadline`、`suggestion/avoid`）と理由（`callout`）。条件つきは上に「条件つき」（`suggestion/conditional`）と「もし〜なら、〜」。完了のボタンは 17.2 で足す（17.1 で追加）。19.4 で、左の作業のアイコンを、直径 `icon/xl` の円（地は作業の種類の色 `color/care/*`）に白抜きのアイコン（`icon/md`、`bg/surface`）にした（植物の一覧のカード・カレンダーの完了の印とそろえる。2026-11-28 にユーザーが決定）。OverdueBadge は、植物名の右ではなく、植物名の下の行に出す（名前の長さで位置が変わらないように。2026-11-28 にユーザーが決定） |
| CareKindIcon | オリジナルのアイコン＋作業の種類の色。線と塗り、大きさ sm / md / lg。オリジナルができるまでは 4.1 の仮置きのシンボル（iOS：SF Symbols、Android：Material Symbols の water_drop・compost・potted_plant・content_cut・eco）を作業の種類の色で塗る。読み上げでは読ませず、種類の名前をいっしょに出す（16.3a で実装） |
| SuggestionCard | 提案の種類のアイコンと色、本文 `body`、理由 `callout`、採用・見送りのボタン。地 `bg/surface`、`border/subtle` の枠、角丸 `radius/lg`、内側 `space/lg`。種類は色だけに頼らず、種類の名前（「おすすめ」など、`subheadline`、`suggestion/*` の色）を上に出す。アイコンはオリジナルができてから（16.2c で実装） |
| Badge | `caption`、角丸 `radius/sm`、色は役割の色の subtle を背景に。期限切れ・ロール・一時停止中。`tone`：accent（`accent/subtle` の地＋`accent` の文字）/ neutral（`bg/subtle` の地＋`text/secondary` の文字）。RoleBadge はこれを使う（16.3a で部品にした）。`onTint`：地が `accent/subtle` の上（目立たせた行）に置くときは、地を `bg/surface` にする（17.4 で追加） |
| Button（アプリの層） | 主（`primary`）：アクセントの背景＋`on-accent` の文字。副（`secondary`）：`accent` の枠だけ。危険（`destructive`）：`danger` の枠と文字。削除など取り消せない操作に使い、押したら OS の確認のアラートを出す。高さ 44pt 以上、角丸 `radius/md`、文字 `headline`。文字の前にアイコン（`icon/md`、文字と同じ色）を置ける（削除のごみ箱、アーカイブの箱など。2026-12-22〜23 に追加）。フォームの保存のボタンは使わず、FormHeader の ✓ にする（2026-12-23） |
| IconButton | 画面の中に置く、アイコンだけのボタン（アプリの層）。押せるとわかるように丸の背景を付ける。iOS 26：OS のガラスの丸（影も OS）。Android と iOS 26 より前：`bg/surface` の丸に薄い影。アイコン `icon/md`。形は植物の詳細の右上の「編集」（OS のヘッダーのボタン）に合わせる（2026-12-23 にユーザーが指示。`accent` の枠の丸は周りと調和しなかった）。ほかのボタンの中に入れない（読み上げで選べなくなる）。ヘッダーのボタンは HeaderIconButton |
| Divider | 区切りの線。`border/subtle` の `borderWidth/hairline`。読み上げでは読ませない。まとまりの間を分けるときに使う：季節ごとの間隔の入力の間、お手入れの編集のフォームと下の操作（一時停止・削除）の間、植物の編集のフォームと下の操作（アーカイブ・削除）の間（フォームとボタンは別物だと示すため。2026-12-25）、植物のまとめの詳しい情報の行の間（2026-12-23〜25 にユーザーが指示）。フォームの項目の間には入れない（2026-12-25 にユーザーが「不要」と判断） |
| InfoNote | 注意書き（操作の補足・説明）。先頭に丸 i（iOS：`info.circle`、`icon/sm`、`text/secondary`）、文字は `footnote` の `text/secondary`。「情報である」ことをはっきり見せる（2026-12-23 にユーザーが指示）。エラーの文（`danger`）と状態の表示には使わない。任意の項目であることは注意書きにせず、見出しに「（任意）」を付ける（2026-12-23） |
| HelpSheet | 画面の説明のシート。ヘッダーの「ⓘ」から OS のシートで開き、中身の高さで開く（スクロールしない）。先頭に一言の前置き（`subheadline`）、その下に「どの画面で・何ができるか」を、IconCircle つきのカード（題名 `headline`、説明 `subheadline` の `text/secondary`）で2〜4個並べる（TODAY-07 の長押しアクションの説明の形。2026-12-23 にユーザーが指示）。シートの地は不透明（`bg/base`。後ろが透けて読みづらかったため） |
| EmptyState | イラスト、`title3` の見出し、`subheadline` の説明、任意のボタン。イラストはオリジナルができてから（17.1 で、見出しと説明とボタンで実装） |
| OverdueBadge | Badge（accent）で「3日過ぎています」。TaskCard の植物名の右に出す（17.1 で追加）。植物の詳細の TaskListItem にも出し、目立たせた行（地が `accent/subtle`）の上では地を `bg/surface` にしてバッジの形を見せる（17.4） |
| ListRow（一覧の項目） | 背景 `bg/surface`（押している間は `bg/subtle`）、高さ 44pt 以上、内側 左右 `space/lg`・上下 `space/md`、下に `border/subtle` の区切り線。題名 `body`、補足 `footnote`、右の値 `body` の `text/secondary`。選択中の印・進む印を右に出す。取り消せない操作の項目は、文字を `danger` にする（15.1 で追加）。右端に操作のボタン（Button の副）を置ける。置くときは項目そのものを押せなくし、操作はボタンだけにする（15.2 で追加）。一覧の中の操作の項目（「＋ 新しい置き場所」など）は、文字を `accent` にする（16.2b で追加）。左にアイコンなどを置ける（`leading`。16.3a で追加）。補足の下に、注意などの行を置ける（`footer`。16.3c で追加）。目立たせる形（`emphasized`）：地を `accent/subtle` にし、左に `status/overdue` の帯（`borderWidth/emphasis`）。帯のぶん左の内側を狭めて、中身の位置をほかの行とそろえる。色だけに頼らず、バッジなどの言葉もいっしょに出す（17.4 で追加）。カードの形（`card`）：ものを並べる一覧（植物の一覧・植物の詳細のタスク・履歴・メモ・カレンダーの日付の詳細）は、項目ごとの角丸のカードにする。左右に `space/lg` の余白、角丸 `radius/lg`、`border/subtle` の枠（`borderWidth/hairline`）で囲み、カードの間を `space/sm` 空ける。目立たせるカードは、枠そのものを `status/overdue` の `borderWidth/thick` にする（帯は付けない）。設定などの項目は、これまでどおり行の形（19.4 で追加。2026-11-24 にユーザーが「角丸のカードにした方がいい」と言った）。削除の行（`deleteIcon`）：先頭にごみ箱のアイコン（iOS：`trash`、Android：`delete`、`icon/md` の `danger`）を付ける。アプリ全体の削除の行（植物・お手入れ・記録・メモ・置き場所・世帯・メンバーを外す・アカウントの削除）で使う。退出や招待の取り消しは削除ではないので付けない（2026-11-28 にユーザーが決定） |
| ListCard | 行をまとめる1枚のカード。`bg/surface`、角丸 `radius/lg`、`border/subtle` の `borderWidth/hairline` の枠、左右に `space/lg` の外側の余白。中に ListRow（card でないもの）を並べ、行の下の線で分ける。設定のアプリのカード、スキップの理由、植物の詳細のお手入れで使う（2026-12-25 にユーザーが「設定画面の通知設定とかのリストと同じように」と指示して部品にした） |
| FormField | 見出しは FieldLabel。入力欄は背景 `bg/subtle`・角丸 `radius/md`・高さ 44pt 以上、エラーのときは枠を `danger` にし、入力欄の下に理由を `footnote` の `danger` で出す（15.1 で追加）。複数行の欄は行数ぶんの高さを最初からとり、入力に合わせて伸びる。文字数の上限がある欄は、下の右に「123 / 2000」（`footnote`、`text/secondary`。超えたら `danger`）を出す（17.3b で追加）。任意の項目は、見出しに「（任意）」を付ける（「理由（任意）」。2026-12-23 にユーザーが指示） |
| FieldLabel | フォームの項目の名前（「作業の種類」「間隔」「次の予定日」など）。`subheadline` の大きさを Semibold・`text/primary` にし、入力の文字（`body`）より小さくして名前と中身を分ける。FormField・ChoiceField・DateField・IntervalInput の外側の見出し・SeasonalIntervalEditor・植物の種類の欄で使う。はじめは `text/secondary` の細字だったが、黒の太字にしてフォームの構造を見えやすくした（2026-12-23 にユーザーが指示） |
| FormHeader | フォームのモーダル・シートのヘッダー。左に ✕（閉じる。iOS：`xmark`、標準のガラスの丸）、右に ✓（保存。iOS：`checkmark`、`accent` で塗った丸 `prominent`）。フォームの下の保存のボタンの代わり（作成も編集も。2026-12-23 にユーザーが指示）。iOS 26 は OS のヘッダーのボタン、Android と iOS 26 より前は HeaderIconButton で同じ形。送信中・変更がないときは ✓ を押せなくする。読み上げの名前は、もとの保存のボタンの文字（「保存」「登録する」など）。入力を変えたあとに ✕ を押すと、OS の確認のアラート（「変更を破棄しますか？」、［破棄］（危険）／［編集を続ける］）を出し、下に引いて閉じる操作も止める |
| PlantListItem | 植物の一覧（PLANT-01・PLANT-05）の正方形のカード。2列のグリッドに並べ、列と行の間は `space/sm`、左右に `space/lg`。`bg/surface`、角丸 `radius/lg`、`border/subtle` の枠、内側 `space/md`（右だけ、矢印のぶん `icon/sm` を足す）。上の段に植物のアイコン（IconCircle の `lg`。直径 `icon/xl`＋`space/lg`（56pt）、`accent/subtle` の円に `accent` の iOS：`leaf`・Android：`potted_plant`。写真がない MVP の代わり。大きさは 2026-12-24 にユーザーが「もう少し大きく」と指示、色は 2026-12-25 に植物のまとめのアバターとそろえた）。その下に植物名（`headline`、1行。はみ出す分は末尾を「…」）と置き場所・種類（`footnote`、`text/secondary`、1行）。左下に次のお手入れ：直径 `icon/xl` の円（地は作業の種類の色 `color/care/*`）に白抜きの作業のアイコン（`icon/md`、`bg/surface`）、その右に作業の名前（`footnote` の太字、作業の種類の色）と日付（`footnote`）を縦に並べ、円の高さに収める。予定がなければ「予定なし」（`text/secondary`）。右端の上下の中央に、詳細へ進む矢印（`chevron.right`、`icon/sm`、`accent`、背景なし。カード全体が押せることを伝える印）。押している間は地を `bg/subtle`。状態：通常 / 置き場所未設定 / 予定のタスクなし / アーカイブ済み（予定の代わりに「〇月〇日(曜)にアーカイブ」。`archived`）（16.2a で追加、16.2d でアーカイブ済みを足した。19.4 で正方形のカードに改め、2026-11-26〜28 にユーザーと配置を決めた。矢印は「ユーザーに操作を促すデザインは大事」による） |
| FilterChips | 横に流れるチップの並び。チップは高さ 36pt（上下に余白を足して、押せる領域を 44pt 以上にする）、角丸 `radius/full`、内側 左右 `space/md`、文字 `subheadline`。選択中は 地 `accent` ＋ 文字 `on-accent`、選択していないものは 地 `bg/subtle` ＋ 文字 `text/primary`（16.2a で追加） |
| DateField | 見出しは FieldLabel。欄は ChoiceField と同じ行（日付か「未設定」と、進む印）。押すと、iOS は OS のシートに OS のカレンダー（inline の DatePicker、色は `accent`）を出し、［決定］で欄に入れる。任意の項目なら［未設定に戻す］で空にする。下に引くと変えずに閉じる。Android は OS の日付のダイアログ（任意の項目なら、欄の下に「未設定に戻す」）。選べる最初の日・最後の日を決められる。iOS の部品は、端末の言語ではなくアプリの言語で出す（16.2b で追加。2026-12-22 にユーザーが指示して、compact の DatePicker と欄の下の「未設定に戻す」から改めた） |
| TaskListItem | ListRow の形で、植物の詳細では ListCard の中に並べ（行の間は線。2026-12-25 にユーザーが指示。それまでは1件ずつのカード）、左に CareKindIcon（`icon/lg`）、題名に作業の名前、補足に間隔（季節ごとの間隔の季節なら「今：夏 4日ごと」）・次の予定日、その下に実行条件。一時停止中は Badge（neutral）を題名の右に出し、次の予定日を出さない（16.3a で追加）。植え替えの時期の注意があれば、いちばん下に、警告のシンボル（`icon/sm`、`accent`）と「注意：」から始まる1行（`footnote`、`text/primary`）を出す（色だけに頼らず、言葉で示す。16.3c で追加。`suggestion/avoid` の色では気づきにくいと言われたので改めた）。期限切れなら、ListRow の目立たせる形（地 `accent/subtle`、左に `status/overdue` の帯 `borderWidth/emphasis`）にし、題名の右に OverdueBadge を出す（17.4 で追加） |
| RecordListItem | 履歴の記録（PLANT-11）。ListRow の形で、左に CareKindIcon（`icon/lg`）、題名に作業の名前、補足の1行目に「完了」または「スキップ」・実施日（追加の記録なら「追加の記録」を足す）、2行目に対応したメンバー名、スキップの理由があれば「理由：…」。完了とスキップは色ではなく言葉で区別する。編集者以上は押すと記録の編集（PLANT-12）（17.3a で追加） |
| NoteListItem | メモ（PLANT-13）。本文を全文（`body`、`text/primary`）、その下に作成日時・作成者（`footnote`、`text/secondary`）。編集したメモは「・編集済み」を足す。書いた本人とオーナーだけ押せる（編集へ）（17.3b で追加） |
| IconCircle | `accent/subtle` で塗った円に、`accent` の OS のシンボル。大きさは `md`（直径 `icon/xl`、シンボル `icon/md`。カードの先頭）と `lg`（直径 `icon/xl` ＋ `space/lg`、シンボル `icon/lg`。植物のまとめなど画面の上のまとめ）。家・アクション・植物など、作業の種類ではないアイコンを目立たせるときに使う。直径を直接決めることもできる（`diameter`。シンボルは直径の半分。植物のまとめのアバターで使う）（19.4 で追加。世帯の切り替え・設定・世帯の管理・長押しアクション・植物のまとめ・植物の一覧のカードで使う） |
| CareKindCircle | 作業の種類の色（`color/care/*`）で塗った直径 `icon/xl` の円に、白抜きの作業のアイコン（CareKindIcon の `icon/md`、`bg/surface`）。今日のカード（TaskCard）・植物の一覧のカード・植物の詳細のお手入れ（TaskListItem）・履歴（RecordListItem）・カレンダーの日付の詳細の予定でそろえて使う。sm（直径 `icon/lg`、アイコン `icon/sm`）は、最後にしたお手入れ（LastPerformedCard）の小さなカードと、お手入れの編集の「作業の種類」の行（名前 `body` の左に `space/sm` 空けて。2026-12-23）で使う（19.4 で追加。2026-11-30 にユーザーが「色の円にそろえて」と決定） |
| CalendarDayMarker | カレンダーの日のマスの印（PLANT-15）。直径 18pt の円に CareKindIcon（`icon/xs`）。完了：作業の種類の色（`color/care/*`）で塗った円に `bg/surface` のアイコン。予定：種類の色の枠（`borderWidth/hairline`）の円に種類の色のアイコン。スキップ：`text/tertiary` の点線の枠の円に `text/tertiary` のアイコン。色だけに頼らず、円の形で状態を示す。1つのマスに2つまで（17.3c で追加） |
| LastPerformedCard | 作業の種類ごとの最後にした日（PLANT-11 の上）。`bg/surface`、角丸 `radius/lg`、`border/subtle` の枠、内側 `space/md`。1行目に CareKindCircle の sm と作業の名前（`subheadline`）を `space/sm` 空けて、2行目に日付（`headline`）、3行目に「2日前」（`footnote`、`text/secondary`）。横に `space/sm` 空けて並べ、横にスクロールする（19.3 で追加） |
| ProfileSummary | 設定（SET-01）のいちばん上のプロフィールのまとめ。`bg/surface`、角丸 `radius/lg`、`border/subtle` の枠、内側 `space/lg`。左にアバター（Avatar の lg）、右に表示名（`title3`、1行）と、サインインに使っているアカウント（「Apple でサインイン中」、`footnote` の `text/secondary`）。押すとプロフィールの編集（SET-02）を開く：右端に進む印（ListRow の navigates と同じ「›」の `text/tertiary`）、押している間は地を `bg/subtle`（19.4 で追加。押せるようにしたのは 2026-12-25） |
| Avatar | アバター。写真の機能がない（MVP）ので、`accent/subtle` の円に、名前の最初の1文字（`initial`。設定のプロフィール）か人のアイコン（`person`。`person.fill` を `icon/md` の `accent`。世帯の管理のメンバー）を出す。md：直径 `icon/xl`、`headline`（世帯の管理のメンバー）。lg：直径 `icon/xl`＋`space/lg`、`title2`（設定のプロフィール）。読み上げでは名前のほうを読ませる（19.4 で追加） |
| PlantSummary | 植物の詳細（PLANT-10）のタブの上の、植物の基本情報のカード。地 `bg/subtle`、角丸 `radius/lg`、内側 `space/md`、左右の外側 `space/lg`。下のセグメントとの間は `space/2xl`。左に植物のアバター（`accent/subtle` の円に `leaf` の `accent`。写真がない MVP の代わり）。直径は右の情報の高さに合わせ、上限 96pt、上下の中央に置く。アバターと情報の間は `space/lg`。右に名前（`title2`、2行まで）と、詳しい情報の表：種類・置き場所・お迎え日の3行。項目名は左（`subheadline` の `text/secondary`）、値は右端（`subheadline` の `text/primary`、1行、はみ出す分は末尾を「…」）、行の上下に `space/xs`、行の間に Divider。お迎え日は曜日なしの「2026年12月22日」（幅を空けるため）。読み上げは行ごとに「種類、モンステラ」（19.4 で追加。2026-12-23〜24 にユーザーと形を決めた。上端そろえ・「うちに来て N日目」も試したが、やめた） |
| IntervalInput | 数の入力欄（FormField と同じ見た目、幅は固定、数字のキーボード、プレースホルダー「例：7」）＋単位の OS のセグメントの切り替え（日・週・か月）＋「ごと」を横に並べる。見出しは外側に出すか（FieldLabel）、隠して読み上げだけに使う（`labelHidden`。年間共通の間隔）。季節の見出し（春（3〜5月）など）は `text/secondary` のまま（16.3a で追加） |
| SeasonalIntervalEditor | お手入れの「間隔」の欄。見出し「間隔」（FieldLabel）の下に OS のセグメント「年間共通 / 季節ごと」（文言はユーザーテストまで固定）。その下を左右 `space/md` 下げて、選んだ方の説明（`footnote`、`text/secondary`、アイコンなし。「1年を通して、同じ間隔でお手入れします」「季節に合わせて、お手入れの間隔を変えられます」）と入力：年間共通は IntervalInput を1つ、季節ごとは春・夏・秋・冬の IntervalInput を Divider（上下 `space/md`）で分けて縦に並べる。季節ごとの間隔があれば、それが年間共通の間隔より優先される（16.3a で追加。2026-12-23 にユーザーの仕様で、スイッチからセグメントに改めた。「周期」の言葉は「間隔」にした） |
| HeaderTextButton | ヘッダーの右の文字のボタン（「追加」「編集」）。`headline` の `accent`、背景なし（iOS 26 のガラスの背景も消す）。（16.2b で追加。はじめは世帯名（HouseholdSwitcher）とそろえていたが、世帯名は 2026-12-18 に `text/primary` と下向きの山形のシンボルに改めた）。押せる領域は、ビューの枠そのものを高さ・幅とも `size.tapMin`（44pt）以上にする（`useHeaderHitArea`）。iOS のネイティブのヘッダーに埋め込んだビューは枠の外のタッチを受け付けず、`hitSlop` が効かないため。ヘッダーに置く自作の部品はすべてこれを使う（17.2c で、押しても反応しないことがある不具合を直した） |
| HeaderIconButton | ヘッダーの右の、アクセントの色で塗った丸いアイコンのボタン（植物の一覧の「追加」の「＋」）。iOS 26 は OS のヘッダーのボタン（`variant: prominent`、`tintColor` に `accent`、SF Symbols）で描き、背景も OS に任せる。Android と iOS 26 より前は、直径 `icon/lg` の `accent` の円に `onAccent` のシンボル（`icon/sm`）。押せる領域は 44pt 以上（`useHeaderHitArea`）。読み上げは「追加」など動詞の名前（19.4 で追加。植物と「＋」を合わせたアイコンは標準にないので、「＋」にした）。形は2つ：`prominent`（既定。`accent` で塗った丸。「追加」などその画面の主な操作）と、標準の形（iOS 26 はガラスの丸に `accent` のアイコン、Android はアイコンだけ。「編集」の `pencil`）。アプリ全体の「編集」は文字のボタンではなく、鉛筆のアイコンのボタンにする（2026-11-28 にユーザーが決定）。押せなくする（`disabled`。不透明度 0.4）ことができる。ヘッダーの右にいくつか並べるときは、渡した順に左から並べ、いちばん右にその画面の主な操作（`prominent`）を置く（置き場所の一覧の「ⓘ」と「＋」。2026-12-23） |
| ChoiceField / ChoiceSheet | 決まった選択肢から1つを選ぶ欄。見出しは FormField と同じ、欄は ListRow（今の値を題名に、進む印つき）を角丸 `radius/md` で切り抜く。押すと OS のシート（モーダル）で、選択肢を ListRow の一覧（選択中の印つき）で出す。都道府県と置き場所の環境の項目で使う（16.1 で追加）。シートの最後に操作の項目（「＋ 新しい置き場所」）を置ける（16.2b で追加） |
| Toast | 操作の結果（「保存しました」など）を、タブバーの上に3秒だけ出す。地 `text/primary`・文字 `bg/base`（反転して画面の内容と区別する）、`callout`、角丸 `radius/md`、内側 左右 `space/lg`・上下 `space/md`。押す操作はなく、画面の読み上げにも伝える。取り消しのボタンつきは TODAY-02 のスナックバー（15.2 で追加） |
| Snackbar | 取り消しのボタンつきの知らせ（TODAY-02）。Toast と同じ地・文字・位置で、右に「取り消す」（`headline`、`accent/subtle` の文字）。5秒で消える。連続したときは最後の1件だけを出す（17.2a で追加） |
| CompleteButton | 完了の丸いボタン（TaskCard の右）。36pt の円（押せる領域は周りの余白で 44pt 以上）、`accent` の枠（`borderWidth/thick`）と、中にチェックのシンボル（`icon/md`、`accent`）。押している間は地を `accent/subtle` にする（17.2a で追加） |
| SelectionCheck | 選択モードの、選んだかの印（TaskCard の右）。24pt の円。選んでいれば地 `accent` に白（`on-accent`）のチェック、選んでいなければ `text/tertiary` の枠（`borderWidth/thick`）。読み上げはカードの選択の状態で伝える（17.2c で追加） |
| SegmentTabs | 画面の中の切り替え（ホームの「お手入れ」「提案」）。OS のセグメント（高さは、お手入れの「間隔」のセグメントと同じ）。文字の大きさは OS が決め、アプリから変えられない（2026-12-23 に試した）。件数のチップ（1件以上のとき）は、セグメントの上に重ねて、タブの名前の右（`space/xs` 空けて）に置く：直径 `icon/md`、角丸 `radius/full`、`footnote` Bold・等幅。選んだタブは `accent` の地に `on-accent`、ほかは `accent/subtle` の地に `accent`（セグメントの色とは別）。読み上げは「お手入れ、8件」。上の余白は `space/md`、中のカードは左右に `space/md` 下げて、セグメントの中のまとまりに見せる（2026-12-20 に自作したが、2026-12-23 にユーザーが OS のセグメントに改めた。アプリらしさのために自作のセグメントを作るかは、あとで考える） |
| WeatherCard | 背景は天気ごとの `weather/card/*`（快晴・晴れ時々くもりは `clear`、くもりは `cloudy`、雨・雷雨は `rain`、雪は `snow`）、枠なし、角丸 `radius/xl`（ホームの先頭にいつもあるカードなので、ほかのカードと区別する。2026-12-20）、左右の内側 `space/lg`。天気の円に `bg/surface` の縁（`borderWidth/thick`）。上下2段。上段：左に天気の円（72pt、地とシンボルは 1.5 の天気の色）、右に最高気温（40pt Bold、`weather/temp-max`）「/」（`text/tertiary`）最低気温（26pt Semibold、`weather/temp-min`）。気温は文字の段より大きい、このカードだけの大きさ、気温の右に縦に並べて右端にそろえ、傘のアイコンと降水確率・「湿度」の見出し（`subheadline`、`text/secondary`）と値（17pt Medium。降水確率と湿度の値はどちらも `text/primary`。2026-12-18 にユーザーが指示で、行の右端もそろえる）。円と気温の間・気温と降水確率の間は `space/lg`（幅が足りなければ、降水確率と湿度は気温の下に回り込む）。数字は等幅（tabular-nums）。天気の名前の文字は出さない（読み上げには含める）。下段：`bg/surface` の区切り線（上 `space/lg`、下 `space/sm`）の下に、左に地名（`footnote`、`text/secondary`）、右に帰属のリンク（`caption`、`text/secondary`）（weather-advice 6.2。2026-12-17 にユーザーの仕様で改めた） |
| QRCodeView | 模様 `qr/foreground`、地 `qr/background`、周りに `space/lg` の余白（読み取りに必要な余白を兼ねる）、角丸 `radius/lg`。大きさは画面の幅に合わせ、最大 240pt（15.2 で追加） |
| QRScanner | カメラの映像を画面全体に出し、OS のカメラの許可のダイアログを使う。許可がないときは、説明と「カメラを使う」、拒否されたあとは「設定を開く」のボタンを出す（15.2 で追加） |

---

## 6. Figma への反映（メモ）
- Figma は無料プランで使う（`decisions/0003`）
- 変数のコレクション：`color`、`space`、`radius`、`size`。文字はテキストスタイルにする
- 無料プランで変数のモードが1つしか使えない場合は、ライトの値だけを変数にし、ダークの値はこの文書を正として実機で確認する
