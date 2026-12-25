# 引き継ぎメモ

新しいエージェント（または新しいチャット）で作業を再開するときは、まずこのファイルを読むこと。

**このファイルはバックエンド担当のもの。** アプリ（`mobile/`）の担当は `HANDOFF-mobile.md` を読む。

- バックエンド担当がコミットしてよいファイル：`server/`、`api/openapi.yaml`、`mobile/src/api/schema.d.ts`（`openapi.yaml` から生成したもの。`openapi.yaml` と一緒にコミットする）、`Makefile`、`compose.yaml`、`dev/`、`docs/decisions/`、`docs/backlog.md`、`HANDOFF.md`、`tasks.md` のバックエンドのタスク（1〜13）の行
- コミットはパスを指定して行う（`git add <ファイル>` → `git commit -m "..." -- <ファイル>`）。`git add -A` や `git add .` は使わない
- `docs/decisions/` に記録を足すときは、作る直前にフォルダの最新の番号を確かめる
- タスクの区切りで、`HANDOFF-mobile.md` の「バックエンドへの依頼」を確かめる。API の変更の依頼は、`openapi.yaml` を変えて対応し、依頼に「対応済み」とコミットを書き添える

## 現在の状況（2026-11-08 時点）
- 仕様駆動開発（Kiro 方式）で、**要件・設計・タスクの3つのフェーズがすべて承認済み**
- 実装フェーズ中。**完了したタスク：1.1**（Go の API サーバーの雛形、ローカル開発環境）、**1.2**（API 定義、コードの生成、エラーの変換）、**1.3**（DB のスキーマ、migrate、sqlc、結合テストの基盤）、**2.1**（ID トークンの認証、`/v1/me`）、**2.2**（端末の登録・解除、`/v1/me/devices`）、**3.1**（次回予定の計算と季節の判定、`domain/schedule.go`）、**3.2**（植え替えの適期の判定、`domain/repotting.go`）、**4.1**（ロールにもとづく権限の判定、`domain/role.go`・`app/authorizer.go`）、**4.2**（世帯の作成・一覧・変更・削除、`/v1/households`）、**4.3**（メンバーの管理・退出・オーナー権限の移譲・通知設定）、**5.1**（招待の発行・一覧・取り消し）、**5.2**（招待の確認と参加、レート制限）、**6.1**（植物マスタ・初期データ・検索）、**6.2**（置き場所の登録・変更・削除）、**6.3**（植物の登録・一覧・編集・削除・アーカイブ）、**7.1**（お手入れタスクの作成・一覧・変更・削除、作成画面の初期値）、**7.2**（タスクの一時停止と再開）、**8.1**（完了の記録と、重複の防止）、**8.2**（スキップの記録）、**8.3**（取り消しと、まとめて完了）、**8.4**（記録の編集・削除と、履歴の取得）、**9.1**（今日やること一覧）、**9.2**（植物ごとのメモ）、**9.3**（植物ごとのカレンダー）、**10.1**（助言プロバイダの共通の仕組み、提案の一覧・採用・見送り）、**10.2**（植え替えのプロバイダ、植物の登録・タスクの変更とのつなぎ込み）、**11.1**（変更イベントの発行と、pg_notify での配信）、**11.2**（WebSocket での購読と配信、`/v1/ws`）、**12.1**（定期ジョブの実行基盤、FCM での送信）、**12.2**（完了通知・参加の通知の送信ジョブ）、**12.3**（リマインダーの送信ジョブ）、**12.4**（季節の切り替えのジョブ、日次の助言のジョブ）、**13.1**（アカウントの削除、`DELETE /v1/me`）。**バックエンドのタスク（1〜13）はすべて完了**
  - サーバーの起動方法・環境変数は `server/README.md` を参照
- 仕様：`.kiro/specs/household-plant-care-mvp/`
  - `requirements.md`：要件（20項目、EARS の考え方で日本語化した受け入れ基準）
  - `design.md`：技術設計（構成図、設計判断、API、データモデル、テスト戦略）
  - `tasks.md`：実装タスク（大項目20、サブタスク47）
  - `spec.json`：フェーズと承認の状態
- ステアリング：`.kiro/steering/`（`product.md` / `tech.md` / `structure.md`）

## 次にやること
- バックエンドのタスク（1〜13）はすべて終わった。次にやることは、下の「方針の変更（2026-12-07）」の順
- タスクの区切りで、`HANDOFF-mobile.md` の「バックエンドへの依頼」を確かめる
- API 定義は `api/openapi.yaml`。変えたら `make gen-api`。アプリの型の生成は、`mobile/` を作るタスク 14.1 から有効になる（その際 `openapi-typescript` を devDependency にする）。生成し直し忘れの確認は `make check-gen`
- **タスクは1つずつ進める**（1.1 → 1.2 → 1.3 → 2.1 → 2.2 → 3.1 → 3.2 → 4.1 → 4.2 → 4.3 → 5.1 → 5.2 → 6.1 → 6.2 → 6.3 → 7.1 → 7.2 → 8.1 → 8.2 → 8.3 → 8.4 → 9.1 → 9.2 → 9.3 → 10.1 → 10.2 → 11.1 → 11.2 → 12.1 → 12.2 → 12.3 → 12.4 → 13.1）
- 世帯のデータを扱うユースケースは、最初に `Authorizer.Require(userID, householdID, action)` を通す（メンバーでなければ 404、ロール不足は 403）
- 世帯のデータを変える書き込みは、`postgres.withChanges` のトランザクションで行い、`ch.add(...)` で変更イベントを足す（コミットの直前にバージョンを進めて `pg_notify`）。書き込みを足したら、`TestChanges_EveryWrite` にも足す。操作した人は認証の middleware が `app.WithActor` で context に入れる。受け取りは `postgres.ChangeListener` で、`ws.Hub.Publish` に渡して、世帯を購読している WebSocket の接続に配る（docs/decisions/0029）
- WebSocket は `GET /v1/ws`（`Authorization` ヘッダーで認証）。接続したアプリは `subscribe {householdIds}` を送り、`ws.Hub` が `Authorizer.Require(..., read)` で所属を確かめて購読させる。メンバーの削除・ロールの変更のイベントで、本人の接続に `membership_revoked`・`role_changed` を送る。LISTEN をつなぎ直したとき（`ChangeListener.OnListen = hub.Reset`）と、送り待ちがあふれたときは、接続を閉じてつなぎ直させる。メッセージの取り決めは docs/decisions/0030
- 定期ジョブは `internal/job` の `Job`（`Name`・`Run`）を実装し、`cmd/uchinokusa/main.go` の `newJobs` で `job.NewRunner(...)` に登録する。`POST /internal/jobs/{名前}` で、Cloud Scheduler の OIDC トークン（`JOB_AUDIENCE`・`JOB_SERVICE_ACCOUNT`、ローカルでは未設定でエンドポイントなし）で呼ぶ。同じジョブは advisory lock で同時に1つ。続けて2回動いても結果が変わらないことは、各ジョブがユニーク制約・状態の更新で保証する。プッシュ通知は `app.PushService.Notify(ユーザーたち, domain.PushMessage)` で送り、FCM が UNREGISTERED と答えたトークンは消す（docs/decisions/0031）
- リマインダーはジョブ `reminders`（5分ごと）が、メンバーが最後に使った端末のタイムゾーンで、設定時刻から1時間の間に送る。その日以前の未完了タスク（今日やること一覧と同じ条件）がなければ送らない。1日1回は `reminder_dispatches` のユニーク制約で、記録と送信は1つのトランザクション（docs/decisions/0033）
- 季節の切り替えはジョブ `seasons`（1時間ごと）が、世帯のタイムゾーンで季節の初日の世帯について、季節ごとの周期を持つ有効なタスク（手で変えた予定日を除く）を `max(最後の完了 + 新しい季節の周期, 季節の初日)` に直す。日次の助言はジョブ `daily-advice`（1日1回）で、`daily` のプロバイダがなければ何もしない（docs/decisions/0034）
- アカウントの削除（`DELETE /v1/me`）は `UserRepository.Delete` の1つのトランザクションで行う。世帯の行をロックしてから、ほかにメンバーのいる世帯の唯一のオーナーなら `409 owner_transfer_required`。Apple のトークンの失効と Firebase のユーザーの削除は、コミットの直前に行う（`AccountService.DeleteAccount`）。ユーザーの行は表示名を消して `deleted_at` の印として残す（古い ID トークンで作り直させないため）。Apple の設定は `APPLE_*` の4つ（docs/decisions/0035）
- オーナーは常に1人（ロールの変更で owner は指定できず、交代は移譲だけ）。招待（5.x）でも owner のロールは発行しない
- CORS はルーター全体を包む `withCORS`（`httpapi/cors.go`）。`ALLOWED_ORIGINS` に完全一致するオリジンだけ、プリフライトを認証の前で 204 にし、レスポンス（エラーも）に `Allow-Origin` を付ける。空なら何もしない（本番は空）。WebSocket は対象外（docs/decisions/0036）
- 性能の確認は `server/perf/`（ビルドタグ `perf`、`make test-perf`。Docker が要る）。本番と同じ組み立てのサーバーで、200株・600タスクの世帯の応答時間と、WebSocket 500本の同時接続を確かめる。クエリ・インデックス・Hub を変えたときと、リリースの前に流す。Cloud Run では WebSocket も同時リクエスト数に数えるので、デプロイで上限を上げる（docs/decisions/0038）
- `serve` には環境変数 `INVITE_BASE_URL` が必要（`.env.example` に仮の値あり）
- 通知のアウトボックス（`notification_outbox`）の完了・参加の通知は、ジョブ `notifications`（1分ごと）が「世帯・種類・操作した人」ごとに、最後の行から60秒（最初の行から最大10分）でまとめて送る。行のロック・送信・送信済みへの更新は1つのトランザクション（`OutboxRepository.Dispatch`）。文面は `domain.CompletionNotice`・`MemberJoinedNotice`（docs/decisions/0032）
- 植物マスタ（`server/db/seeds/species.yaml`）は34種。性質を出典つきで入れたのは10種で、残りの24種は名前だけ。性質を足すときは、値ごとに出典を確かめ、`sources` の `fields` に挙げる（`seed` とテストが、出典のない値を拒否する。docs/decisions/0015）
- 置き場所の ID だけのパス（`/locations/{id}`）は、置き場所から世帯を探してから `Authorizer.Require` を通す（`app/location.go` の `authorize`）。植物の ID だけのパス（`/plants/{id}`）も同じ形（`app/plant.go` の `authorize`）。タスクの ID だけのパスも同じ形にする
- アーカイブした植物（`plants.archived_at` が NULL でない）のタスクは、今日やること（9.1）・リマインダー（12.3）の対象から外す。植物の一覧の `nextDueOn` は、有効なタスクの `next_due_on` の最小値（docs/decisions/0017）
- タスクの予定日を手で変えると `care_tasks.due_overridden` が立つ。完了（8.1）で印を外す。スキップ（8.2）の確認日も印を立てる（docs/decisions/0021）。周期を変えても次回予定日は動かさない（docs/decisions/0018）
- 「今日」は世帯のタイムゾーンで決める（`domain.TodayIn`）。現在時刻は Service に関数（`now func() time.Time`）で渡し、テストでは固定する（`CareTaskService` を参照）。タスクの ID だけのパスでは `CareTaskRepository.TimeZoneOf` で世帯のタイムゾーンを取る
- 一時停止中のタスク（`care_tasks.status = 'paused'`）は、今日やること（9.1）・リマインダー（12.3）で `status = 'active'` に絞って外す。再開すると次回予定は `max(今の次回予定, 今日)`。一時停止中のタスクも完了でき、一時停止のままにする（docs/decisions/0019・0020）
- 完了・スキップは `CareRecordRepository` の1つのトランザクションで、`LockCareTask`（行ロック）→ domain の照合（`PlanCompletion`）→ 記録 → タスクの更新 → アウトボックス、の順に行う。スキップ（8.2）も同じ形で、照合は `CheckSkip`（今の回だけ）、アウトボックスには入れない。記録の `prev_next_due_on`・`prev_cycle_seq`・`prev_due_overridden` は取り消し（8.3）で戻す先。取り消しも同じ行ロックを取ってから最新の記録かを確かめる。記録の編集・削除も同じロックの中で行い、予定を決めた最新の完了のときだけ次回予定を計算し直す（docs/decisions/0020・0022・0023）
- メモの編集・削除は、`note.write` に加えて作成者本人かオーナーであることを `Membership.CanModifyNote` で確かめる。植物の ID だけのパスでは、`PlantLocator`（`PlantRepository.HouseholdOf`）で世帯を探す（docs/decisions/0025）
- カレンダーの予定は保存せず、`domain.ExpandPlans` で今の予定日から周期で展開する（2回目からは見込み。期限切れなら今日から数える）。予定の計算を変えるときは、完了の計算（`NextDueAfterCompletion`）とそろえる（docs/decisions/0026）
- 助言プロバイダは `internal/advisor` の `Advisor` を実装し、`cmd/uchinokusa/main.go` の `advisor.NewRegistry(...)` に登録する（10.2 で `advisor.Repotting{}` を登録）。提案を作るきっかけは `SuggestionService.Evaluate(ctx, app.AdviceEvent{...})` で、エラーを返さないので、植物の登録などの後にそのまま呼べる。`create_task` の提案は、作るタスクの周期（`TaskSchedule`）が必須（docs/decisions/0027）。植物の登録と、タスクの予定日に関わる変更（作成・予定日の変更・一時停止・再開・削除）のあとに評価する。予定日の変更で評価し直すと、プロバイダが返さなくなった前の提案は撤回（`expired`）される（docs/decisions/0028）
- DB の結合テストには Docker が必要（起動していないと testcontainers が失敗する）
- エンドポイントを追加するときは、`api/openapi.yaml` → `make gen-api` → `httpapi/server.go` にメソッドを実装、の順。認証は自動でかかり、ハンドラーでは `currentUser(ctx)` でユーザーを取れる
- DB のクエリは `server/db/queries/` に書き、`make gen-db` で生成する。結合テストは `pgtest.New(t)` でテストごとのデータベースを使う
- ユーザーはバックエンド（Go）の実装経験を積みたいので、**プロセスを一緒に確認しながら進めたい**と考えている
  - 各タスクの冒頭で「何を・なぜ作るか」を短く説明する
  - 実装後に、主要な判断（ライブラリの使い方、テストの意図など）を説明する
  - 1つのタスクが終わったら止まり、確認をもらってから次へ進む
- **バックエンドは TDD で進める**（2026-11-04 にユーザーと決定）：テストを先に書き、失敗（RED）を確かめてから実装する。主要な条件（ロック・世帯の条件など）は、実装を壊してテストが落ちることも確かめる
- タスクが終わったら、`tasks.md` のチェックボックスを `[x]` にし、コミットする
- push は大きいタスク（7, 8 など）の単位で行う。サブタスク（8.1 など）ごとにはコミットだけして、そのタスクのサブタスクがすべて終わったらまとめて push する（2026-11-05 にユーザーと決定）

## 方針の変更（2026-12-07。最優先）
ユーザーの方針：**Apple Developer Program は有料なので、MVP でのリリース（TestFlight で家族に配る）は見送る。品質を上げてから、一般公開（Phase 5）でまとめてリリースする**。そのため、Phase 2 以降を進める。

- Apple Developer Program が要る作業（14.4 本番のサインイン、15.3 招待リンクからアプリを開く、18.2 プッシュ通知、TestFlight、APNs の鍵）は **Phase 5（一般公開）へ移す**。roadmap.md・tasks.md の 14〜20・schedule.json はアプリ担当のファイルなので、移すのはアプリ担当
- 本番の環境（Cloud Run・Cloud SQL・Cloud Scheduler・Firebase Hosting・GitHub Actions のデプロイ）は費用がかかるので、**リリースの前（Phase 5）に回す**。下の「2. 本番の環境を用意する」「3. ユーザーにしかできない手続き」は、そのときに使う
- Phase 2 の前に、テスト（20.x）を先に整える。バックエンドは 20.3 のサーバー側
- バックエンドの進める順（2026-12-07 にユーザーに提案）：
  1. アプリからの依頼1（CORS。2026-12-07 に対応済み）・依頼2（招待の内容に世帯の ID。2026-12-09 に対応済み。参加済みのときだけ返し、隠す判定はリポジトリで行う）
  2. 植え替えの時期の既定のルールの見直し（下の 1.。2026-12-09 に対応済み。適期 5〜9月・避ける 11〜2月、docs/decisions/0037）
  3. 20.3 のサーバー側（2026-12-09 に対応済み。目標をすべて満たした。`make test-perf`、docs/decisions/0038）
  4. Phase 2（天気の助言）の仕様を作る（`/kiro:spec-init`）。仕様は API を持つバックエンド担当が作る（2026-12-15 に要件・設計・タスクを承認済み。下の「Phase 2：天気の助言」）

## Phase 2：天気の助言（2026-12-15 に仕様を承認、2026-12-16 に改訂）
- 仕様：`.kiro/specs/weather-advice/`（requirements.md・design.md・tasks.md）。実装は `/kiro:spec-impl weather-advice <タスク番号>` で1タスクずつ進める
- **進み具合（バックエンド）**：1.1・1.2・2.1・2.2・2.3・2.4・3.1・3.2・4.1・4.4・4.5・5.1・5.2 が完了（2026-12-20）。4.2（水やり）・4.3（日差し）と 4.4 の寒さの規則は、出典が見つかるまで保留（ユーザーと決めた。進捗には数えない）。weather-advice のバックエンドのタスク（1〜5）は、保留を除いてすべて終わった。7.1（通しの E2E）はアプリ担当
  - **仕様の追加：タスク 8（2026-12-23、ユーザーと決めた。要件10・11、docs/decisions/0042）**。8.1〜8.6 はバックエンド、8.7 はアプリ担当
    - 寒さの規則（屋外で今日の最低気温 < 10℃）、冬の取り込みの警告（12〜2月の毎日。天気によらない）を足す。どちらも、植物マスタで「冬は室内で管理する」と出典で確かめた種類だけに出す
    - 屋外の助言（暑さ・風・寒さ・冬の警告）は、規則ごとに世帯に1件にまとめ、対象の植物を一覧で持つ。見送りは**メンバーごとの非表示**（見送った人の画面からだけ消える。閲覧者もできる）。冬の警告には「確認したので、この冬は再表示しない」を足す
    - 置き場所の変化（植物の置き場所・種類の変更、アーカイブ、置き場所の室内・屋外の変更、置き場所つきの登録）で、その場で助言を作り直す
    - 8.1 の作り（2026-12-23）：`domain.Species.WinterIndoor`（true か nil。false は検証と DB の CHECK で入れない）、マイグレーション `00010_species_winter_indoor.sql`、`species.yaml` の `winter_indoor`（7種類。シェフレラは入れない）。**アプリへの影響**：種類の応答に `winterIndoor`（任意。true だけ）が増えた（`api/openapi.yaml`・`mobile/src/api/schema.d.ts` を更新済み）。**本番・ローカルの DB は、マイグレーションのあとに `seed` をかけ直すと値が入る**
    - 8.2 の作り（2026-12-25）：マイグレーション `00011_grouped_advice.sql`（`suggestions.group_key`、`suggestion_targets`、`advice_hides`）。`advisor.Proposal.GroupKey`（まとめた提案は情報・今日だけ・タスクなし・重複防止のキーなし。キーは `GroupDedupeKey` で作る）、`SuggestionService.EvaluateHousehold` がまとめて `SaveGroup`・`RetractGroups` する。見送りは `Scope` で分け、まとめた助言は `Hide`（閲覧者も可）。**日次の助言のジョブは世帯ごとの評価になった**（`PlantRepository.AdviceHouseholdIDs`）。1つの植物の評価ではまとめた提案を保存しない（8.6 で置き場所の変化から世帯を作り直す）。詳しくは design.md の「タスク 8.2 の作り」
    - **アプリへの影響（8.2、API と `mobile/src/api/schema.d.ts` を更新済み）**：
      - `TodayList.householdAdvice`（**必須**の配列。`{ suggestion, plants: [{ plantId, plantName }] }`）が増えた。暑さ・風の助言はこちらに出て、`plantAdvice` には出なくなった。植物は名前の順で、一覧を読むメンバーが非表示にした植物とアーカイブした植物は入らない（植物がすべて消えた助言は返らない）
      - `weather.heat_outdoor`・`weather.wind_outdoor` の本文の i18n のパラメーターから `plantName` がなくなった（理由のパラメーターは同じ）。対象の植物は `plants` で示す
      - まとめた助言の見送り（`POST /suggestions/{id}/dismiss`）は、**見送ったメンバーの画面からだけ**、いまの対象の植物を今日まで消す。提案の状態は `pending` のまま返る。**閲覧者もできる**
      - まとめた助言の採用は 409 `not_acceptable`（エラーコードを足した）
      - 変更通知：まとめた助言の作成・更新・撤回・見送りは `suggestion` の `created`/`updated` で届き、`plantId` は付かない。ほかのメンバーの見送りでも `updated` が届くが、取り直しても自分の表示は変わらない
    - 8.3 の作り（2026-12-25）：`advisor.WeatherRules.ColdOutdoorC`（10℃、出典は 0042 の2つの大学の情報）、`advisor.Weather` の `cold_outdoor`、`domain.WinterSeason`（8.4・8.5 でも使う）。結合テストは `postgres/weather_advice_test.go` の `TestWeatherAdvice_ColdWithDatabase`（日付を固定して、秋・冬・南半球を確かめる）
    - **アプリへの影響（8.3）**：屋外の、冬は室内で管理する種類の植物に、冬の期間以外で今日の最低気温が 10℃ を下回る日、まとめた助言 `weather:cold_outdoor` が `householdAdvice` に出る。**アプリが用意する i18n のキー**：`weather.cold_outdoor`（本文。パラメーターなし。室内に取り込む）・`weather.cold_outdoor.reason`（理由。`tempMin`・`threshold`、℃）。API の形は変わらない。偽物の天気の提供元の最低気温は 10.0℃ なので、E2E では出ない
    - 8.4 の作り（2026-12-25）：`advisor.Winter`（ID `winter.v1`、きっかけは日次だけ。8.6 で置き場所の変化を足す）を `newAdvisors` に登録した。`domain.Household.WinterSeasonAt`、`httpapi.Deps.Now`（世帯の応答の `winterSeason` の時計。未指定なら `time.Now`）。結合テストは `postgres/winter_advice_test.go`
    - **アプリへの影響（8.4、API と `mobile/src/api/schema.d.ts` を更新済み）**：
      - 冬の期間（北半球は12〜2月、南半球は6〜8月）に、屋外の、冬は室内で管理する種類の植物があれば、天気によらず毎日、まとめた助言 `winter:winter_indoor` が `householdAdvice` に出る。世帯の地域が未設定でも出る。見送るとその日だけ消え、翌日はまた出る（「この冬は再表示しない」は 8.5）
      - **アプリが用意する i18n のキー**：`winter.winter_indoor`（本文。パラメーターなし。冬は室内に取り込む）・`winter.winter_indoor.reason`（理由。`seasonStart`・`seasonEnd`、月の数字。例：12 と 2 で「12〜2月は冬の期間です。冬は室内で管理する種類です」など。要件10-9）
      - `Household.winterSeason`（**必須**の boolean）が増えた。世帯のタイムゾーンの今日が冬の期間か。8.7 の編集画面の注意に使う
    - 8.5 の作り（2026-12-25）：`domain.DismissInput{MuteThisSeason}`、`Suggestion.MutableForSeason()`、`SuggestionService.Dismiss(ctx, user, id, in)`（引数が増えた）、`SuggestionRepository.HemisphereOf`。結合テストは `postgres/winter_advice_test.go` に足した
    - **アプリへの影響（8.5、API と `mobile/src/api/schema.d.ts` を更新済み）**：
      - `Suggestion.mutableForSeason`（**必須**の boolean）が増えた。冬の警告だけ true。true のときだけ「確認したので、この冬は再表示しない」のチェックボックスを出す
      - `POST /suggestions/{id}/dismiss` に任意の本文 `{ "muteThisSeason": true }` が増えた。見送ったメンバーの画面から、いまの対象の植物を冬の最後の日まで消す（ほかのメンバー・あとで対象になった植物・次の冬には出る）。応答は今までどおりの `Suggestion`
      - `mutableForSeason` が false の提案に true を送ると **422 `validation_failed`、`fields.muteThisSeason = invalid`**（設計のはじめの案の `400 mute_not_supported` ではない）
    - 8.6 の作り（2026-12-25）：`advisor.TriggerPlacementChanged`（`Weather` と `Winter` が受け取る）。`AdviceEvaluator` に `EvaluateHousehold` が増え、`NewLocationService(locations, authz, advice)` の引数が増えた。植物の登録（置き場所つき）・変更（置き場所か種類を送った）・アーカイブ・戻す・削除、置き場所の変更（室内・屋外を送った）・削除の保存のあとで、世帯をまとめて評価する。結合テストは `postgres/placement_advice_test.go`。200株の世帯で置き場所の変更は p95 約 0.7 秒（`perf` の `TestAPI_PlacementChangeTime`）。改善は backlog
    - **アプリへの影響（8.6）**：API の形は変わらない。置き場所を変えると、日次のジョブを待たずに、まとめた助言（`householdAdvice`）が変わり、`suggestion` の変更通知が世帯に届く。8.7 の編集画面の注意のあとで保存すれば、すぐに今日やることの冬の警告に出る
    - **アプリへの影響のまとめ（2026-12-23 に書いた予定。8.2〜8.5 で API まで実装済み。細かい点は上の各タスクの「アプリへの影響」が正）**：暑さ・風の助言は `TodayList.plantAdvice` から新しい `TodayList.householdAdvice`（`{ suggestion, plants: [{ plantId, plantName }] }`）に移る。本文の i18n のパラメーターから `plantName` がなくなる。見送りの要求に任意の本文 `{ muteThisSeason }`、`Suggestion.mutableForSeason`、`Species.winterIndoor`、`Household.winterSeason` が増える。形は design.md の「API の取り決め」。**6.3 の表示と、7.1 の E2E の暑さの助言の手順は、8.2 のあとで 8.7 として直してほしい**（7.1 を今のまま仕上げると、8.2 で `plantAdvice` に暑さの助言が出なくなる）
  - **アプリへの連絡（7.1、2026-12-20）**：偽物の天気の提供元に「あつい市」を足した（上の「E2E 用の偽物の天気の提供元」）。7.1 の助言の確認は、世帯の市区町村を「あつい市」にし、屋外の置き場所に植物を置いて行う。天気を理由にしたスキップは、雨の規則（4.2）が保留のため 7.1 から外した（tasks.md の 7.1 に書いた）
  - 5.2 の作り：性能のテスト（`server/perf/api_test.go` の `addWeather`）に、予報と2年分の天気の助言を加えた。提案の表を丸ごと読んでいたので、未回答の提案の部分インデックス（`db/migrations/00009_suggestions_pending_index.sql`）を足した。今日やること一覧の p95 は約8ms（目標 300ms）
  - 5.1 の作り：`GET /households/{hid}/today` が `weather`（今日の天気）と `plantAdvice`（タスクに結びつかない助言）を返す。`app.TodayService.addWeather`、`postgres.TodayRepository.Weather`・`PlantAdvice`（`db/queries/today.sql` の `GetTodayWeather`・`ListPlantAdvice`）。古いかどうかは `domain.ForecastStale`（取得から12時間を過ぎたら古い）
  - **アプリへの影響（5.1）**：今日やること一覧の応答に、`weather` と `plantAdvice` の中身が入るようになった（これまでは、`weather` なし・`plantAdvice` は常に空）。今日やることがない日（`items` が空で `next` がある日）にも入る。`plantAdvice` には、タスクを作る提案（`create_task`）とアーカイブした植物への提案は入らない（API 定義の説明に書いた。`mobile/src/api/schema.d.ts` は生成し直し済みで、型は変わっていない）
  - 4.5 の作り：`cmd/uchinokusa/main.go` の `newAdvisors()` に `advisor.Weather{Rules: advisor.DefaultWeatherRules}` を登録した。日次のジョブ（`daily-advice`）・天気の取得のジョブ（予報が変わった世帯）・地点が決まったときに評価される。流れは `postgres/weather_advice_test.go` の結合テスト（本番と同じプロバイダと規則、ジョブを通す。見送った助言はその日のうちに戻らない、通知の送信待ちが増えない）で確かめている
  - 4.4 の作り：`internal/advisor/weather.go`（`advisor.Weather{Rules}`、ID `weather.v1`）。屋外の植物で、今日の最高気温が 35℃ を超えたら `heat_outdoor`、平均風速が 15 m/s 以上なら `wind_outdoor`（どちらも do・info、今日だけ有効）
  - **アプリが用意する i18n のキー**（4.5 で登録したので、屋外の植物が暑い・風の強い日には届く）：`weather.heat_outdoor`（本文。`plantName`）・`weather.heat_outdoor.reason`（理由。`tempMax`・`threshold`、℃）、`weather.wind_outdoor`（本文。`plantName`）・`weather.wind_outdoor.reason`（理由。`windMax`・`threshold`、m/s）。タスクに結びつかない助言なので、5.1 で今日やること一覧の `plantAdvice` に入る
  - 4.1 の作り：きっかけ `advisor.TriggerWeatherUpdated`、`advisor.Subject.Forecast`（世帯の地点の保存済みの予報）。`SuggestionService` は、日次・天気の更新の評価で、その植物への今日の未回答の提案のうち返さなかったものを撤回する（`RetractForPlant`）。`EvaluateHousehold`・`RetractWeatherAdvice` を足し、`WeatherUpdater`（予報が変わった地点の世帯）と `HouseholdPlaceResolver`（地点が決まった・なくなった世帯）から `app.WeatherAdvice` として呼ぶ
  - **アプリへの影響**：天気の助言の撤回は、既存の `suggestion` の `updated` の変更通知で届く（状態が `expired` になり、一覧から消える）。天気のプロバイダは 4.5 で登録した
  - 3.2 の作り：`internal/advisor/weather_rules.go`（`WeatherRules`・`Threshold`・`Source`・`Validate`・`DefaultWeatherRules`）。`serve` は起動時に `DefaultWeatherRules.Validate()` を呼び、誤りがあれば起動しない。値を足すときは、判断の記録を足し、`TestDefaultWeatherRules` の「出典のない規則は nil」の確認も直す
  - 3.1 の結果（`docs/decisions/0041`）：数値の出典があるのは、屋外の暑さ（最高気温 > 35℃）と風（平均風速 `WindMaxMS` ≥ 15 m/s）だけ。ほかの8つの規則はしきい値を nil にして出さない。**アプリへの影響**：当面、天気の助言は屋外の植物の暑さと風だけで、水やりの助言（雨・湿度）と室内の助言（日差し・窓際の冷え込み）は出ない
  - 出典は検索結果の要約の引用（ページを読む道具が全てのページを断るため。ユーザーが認めた）。確かな出典を探し続ける（`docs/backlog.md`）。値を足すときは、判断の記録を新しく足す
  - 2.4 の作り：`internal/app/weather_update.go`（`WeatherUpdater`。地点の予報を取って保存し、今日・明日が変わった地点の世帯に `weather` を知らせる）、`internal/job/weather.go`（ジョブ `weather-fetch`。pending の世帯の位置を引く → 地点の予報をまとめて取る → 古い予報を消す）、`HouseholdPlaceResolver.ResolvePending`、保存先の `HouseholdRepository.PendingWeather`・`WeatherRepository.NotifyChanged`。位置が決まった直後は、その地点に今日の予報がなければ5秒まで待って取る
  - 2.3 の作り：`internal/app/household_place.go`（`HouseholdPlaceResolver`。世帯の作成・変更のあと、`pending` の世帯の位置を引く）、保存先 `HouseholdRepository.SetWeatherPlace`（pending で地域が変わっていない場合だけ書く）。`main.go` で `WEATHER_PROVIDER` の提供元をつないだ
  - 2.2 の作り：`internal/app/weather.go`（`WeatherProvider`）、`internal/adapter/openmeteo`（予報と地名の検索。固定の応答は `testdata/`）、`internal/adapter/fakeweather`、設定 `WEATHER_PROVIDER`（`internal/config`）。`main.go` へのつなぎ込みは、使い始める 2.3 で行う
- **担当の分け方**：tasks.md の 1〜5 はバックエンド、6 はアプリ、7（通しの E2E）はアプリ（偽物の天気の提供元はバックエンドが 2.2 で用意する）
  - tasks.md の 1〜5 のチェックボックスはバックエンドが、6・7 はアプリ担当が付ける
- **2026-12-16 の改訂**（アプリ担当からの依頼。ユーザーと決定。docs/decisions/0040）：天気の地点は、世帯の地域（都道府県・市区町村）から自動で決める
  - 地名の検索・端末の現在地・位置の設定と解除の操作は、すべてなくした。天気を使うかどうかの設定も作らない（止めるスイッチは backlog）
  - 要件1を書き直し、設計の判断2を「(b) 地域の文字列から座標を引く」に改めた。タスクは 1.3（位置の設定・解除の API）をなくし、1.2 を「位置と天気の状態の保存先」、2.3 を「世帯の作成・地域の変更で位置を引く」に組み直した
  - 地域から位置を引く規則は、Open-Meteo の実際の応答で確かめた（`admin1` は「東京都」のような正式な表記。「世田谷区」はそのままでは見つからず「世田谷」で見つかる、など）。規則と確かめた例は design.md の「openmeteo」の項と 0040
- **アプリ担当への連絡**（HANDOFF-mobile.md はアプリ担当のファイルなので、ここに書く。ユーザー経由で伝える）
  - **改訂した API 定義でタスク 6 を作る**（2026-12-16、`api/openapi.yaml` と `mobile/src/api/schema.d.ts` を更新済み）
    - 消したもの：`PUT`/`DELETE /households/{householdId}/location`、`GET /places`、`SetHouseholdLocationRequest`・`PlaceSearchResult`・`PlaceCandidate`、エラーのコード `not_implemented`・`weather_unavailable`、応答 `NotImplemented`・`BadGateway`
    - 足したもの：`Household.weatherStatus`（必須。`active`／`pending`／`place_not_found`／`region_incomplete`。知らない値のときは状態を出さない）
    - 変えたもの：`Household.location` は `{ label }` だけになった（座標は返さない）。`weatherStatus` が `active` のときだけある。`label` は地域からつくる（例：「東京都 世田谷区」）
    - 世帯の作成・変更（`POST /households`、`PATCH /households/{id}`）は、要求の形もエラーも変わらない。地点が見つからない・提供元に問い合わせられない場合も、成功として返し、状態を `weatherStatus` で示す
    - 状態が変わったら（`pending` から `active` になったときなど）、既存の `household` の変更通知が届く。世帯を取り直す
  - 前回お願いした `errors.ts` への `not_implemented`・`weather_unavailable` の追加は、**不要になった**（コードを消したため）。`TodayList.plantAdvice` は必須のままなので、今日の画面のテストの仮データ（`src/features/today/__tests__/TodayScreen.role.test.tsx`）に `plantAdvice: []` を足す件は残る（2026-12-16 時点で、アプリの型エラーはこの2件だけ）
  - サーバーの実装ができるまで：`weatherStatus` は、地域がそろっていれば `pending`、そろっていなければ `region_incomplete` になる。1.2（2026-12-16）で DB に保存した状態を返すようになったが、2.3（2026-12-17）で、世帯の作成・地域の変更のときに地点を引くようになった。地域がそろっていれば、保存の応答で `active`（`location` つき）・`place_not_found`・`pending`（提供元に問い合わせられなかった）のどれかが返る。2.3 より前からある `pending` の世帯は、オーナーが世帯を保存し直すか、天気の取得のジョブ（2.4）で引かれる。**ローカルのサーバーを使うときは、`go run ./cmd/uchinokusa migrate` でマイグレーション `00007` をかける**（既存の世帯も、地域がそろっていれば `pending` になる）。今日やること一覧の `weather` は、5.1 までは返らない（`plantAdvice` はいつも `[]`）
  - **地名のデータの帰属（GeoNames）**：規約を確かめた（0040）。座標を引くためだけに使い、地名のデータを表示しないので、表示の義務はないと読める。ただし手間が小さいので、アプリの中で確認できる場所（設定のライセンスやクレジットの一覧など）に「Location data based on GeoNames」を載せてほしい。地域の行の近くには要らない。天気の「Weather data by Open-Meteo.com」のリンクは、これまでどおり天気の表示の近くに置く
  - 天気の助言は、既存の提案（`suggestions`）の形で届く。`providerId` は `weather.v1`、文言のキーは `weather.*`
  - 変更通知に `weather` の種類が増える（今日やること一覧を取り直す）。**2.4（2026-12-17）でサーバーが出すようになった**：天気の取得のジョブ（1日4回）と、世帯の位置が決まった直後の取得で、今日・明日の予報が前と変わったときに、その地点の世帯に `entity: "weather"`・`entityId` は世帯の ID・`op: "updated"` で届く
  - 位置が決まった直後の通知の順番：まず `household` の変更（天気の状態が `active` になった）が届き、その地点の予報を新しく取ったときは、続けて `weather` が届く。同じ地点の予報がすでにあるとき（近くにほかの世帯がある、地域を変えても同じ地点になった）は `weather` は届かないので、**`household` の変更で `weatherStatus` が `active` に変わったら、今日やること一覧も取り直してほしい**
  - `expo-location` は要らなくなった（アプリは端末の位置を読まない）
  - **今日の天気に平均の湿度を足した**（2026-12-17、アプリ担当からの依頼。`api/openapi.yaml` と `mobile/src/api/schema.d.ts` を更新済み）：`TodayWeather.humidityMean`（任意。その日の平均の相対湿度、%、0〜100 の整数。わからなければ項目がない）。アプリで一時的に広げた型は消してよい。**外の湿度の予報で、室内の湿度ではない**ので、表示の文言は「湿度」だけにせず、外の天気の一部とわかる形にしてほしい（植物の置き場所の湿度と取り違えないように）。要件3-1・設計・タスク 5.1 も直した。サーバーが今日の天気（この項目を含む）を返すのは 5.1 から
  - **E2E 用の偽物の天気の提供元**（2026-12-17、タスク 2.2 で用意）：サーバーを `WEATHER_PROVIDER=fake` で起動すると、外部の API を呼ばずに、そろった地域に東京の位置と、穏やかな晴れの決まった予報を返す。市区町村を「みつからない市」にすると `place_not_found`、「つながらない市」にすると `pending` のままになる。**「あつい市」にすると、別の地点（`fakeweather.HotPoint`）になり、最高気温 36℃ の暑い晴れの予報を返す**（2026-12-20。屋外の置き場所の植物に暑さの助言 `weather.heat_outdoor` が出る。ふつうの市区町村に戻すと助言は撤回される。`postgres/weather_advice_test.go` の `TestWeatherAdvice_FakeHotCity` で確かめている）。2.3（2026-12-17）でサーバーにつないだので、**`mobile/e2e/run.sh` の環境変数に `WEATHER_PROVIDER=fake` を足してほしい**（アプリ担当のファイルなので、こちらでは触らない）
- 決めたこと：
  - 天気の提供元は Open-Meteo（docs/decisions/0039）。海外に広げるときは Google の Weather API なども比べて見直す
  - 天気の地点は世帯の地域から決める（0040）。地域を変えられるのは、MVP どおりオーナーだけ
  - 園芸の値（しきい値）は、タスク 3 で出典を調べてから決める。出典のない規則は使わない
- Phase 5 の前に確かめること：Open-Meteo の「商用でない使い方」に当てはまるか（Geocoding を含む）、気象庁のデータの利用規約、GeoNames の帰属の扱い。Cloud Scheduler に `weather-fetch`（日本時間 4:30・10:30・16:30・22:30）を登録する

## アプリ担当とユーザーからの引き継ぎ（2026-11-23。上の「方針の変更」で、2・3 は Phase 5 に回した）
（当時の方針：11月中に MVP をリリースする。2026-12-07 に見送り）。バックエンドは、アプリと並行して、次のことを上から進める。進み具合は `docs/roadmap.md` の「MVP：リリース準備（バックエンド）」のチェックボックスに付ける（README の進捗に出る）

1. **植え替えの時期の既定のルールを見直す**（ユーザーの指摘。2026-12-09 に対応済み：適期 5〜9月（夏を含む）、避ける 11〜2月（理由は真冬）、3〜4月・10月はどちらでもない。docs/decisions/0037）
   - ユーザーの言葉：「植え替え時期に関しては夏は問題ないよ。暖かければ3月からOKで、デッドラインは10月の頭くらいまでかな」
   - いまの既定値は `server/internal/domain/repotting.go` の `DefaultRepottingRule`（適期 5〜6月・9月、避ける 7〜8月（真夏）・12〜2月（真冬））。根拠は docs/decisions/0009
   - **値は AI の知識で決めず、出典を確かめて残す**（ユーザーの方針）。ユーザーの指摘を手がかりに出典を探し、案（適期・どちらでもない・避ける月）をユーザーに見せて決める。0009 を置き換える記録を足す
   - 月で判定しているので「暖かければ3月から」は表せない。3月を「どちらでもない」（予定日にしても注意を出さないが、提案日にはしない）にする案などを、ユーザーと決める
   - アプリへの影響：アプリは判定をしていない。提案の `messageKey`（`repotting.initial` / `repotting.avoid`）と `reasonKey`（`repotting.avoid.{midsummer|midwinter|avoid}.reason`）を見て文言を出すだけ。**キーの名前を変えなければ、アプリの変更は要らない**（真夏の注意が出なくなるだけ）。キーを変える・足すときは、HANDOFF-mobile.md に書く
   - 最初の植え替えの提案日（`RepottingRule.Propose`）も変わるので、テストを直す
2. **本番の環境を用意する**（tasks.md にない作業。判断は docs/decisions/ に残す）
   - Cloud Run（API）、Cloud SQL か Neon（DB。コストで選ぶ）、Secret Manager、マイグレーションの流し方
   - Cloud Scheduler に定期ジョブ（reminders 5分・notifications 1分・seasons 1時間・daily-advice 1日）を OIDC で登録する
   - 本番の Firebase のプロジェクト（Apple / Google のサインイン、FCM。APNs の鍵を FCM に登録）
   - 招待用ドメインと、アプリを開くための検証ファイル（`apple-app-site-association`・`assetlinks.json`）を Firebase Hosting に置く。アプリ側（15.3）とそろえるので、パスと Bundle ID は HANDOFF-mobile.md と突き合わせる
   - テストとデプロイを GitHub Actions で動かす
3. **ユーザーにしかできない手続きを、早めにユーザーに頼む**（審査や支払いがあり、日数がかかる）
   - Apple Developer Program への登録（14.4 のサインイン、18.2 のプッシュ通知、TestFlight に必要。アプリ担当も待っている）
   - GCP の請求先の設定とプロジェクトの作成、Firebase の本番プロジェクトの作成
   - 招待用のドメインを決める（取るか、Firebase Hosting の既定のドメインを使うか）
   - アカウントの作成・支払い・規約への同意は、エージェントはせず、ユーザーに手順を示す
4. 20.3（性能の目標の確認）のうち、サーバー側

### README の進捗（アプリ担当が作った。2026-11-23）
- ルートの `README.md` に進捗の表とガントチャートがあり、`scripts/update-progress.mjs` が tasks.md・`docs/roadmap.md` のチェックボックスと `docs/progress/schedule.json` の期間から書き直す
- `.githooks/pre-commit` が、これらのファイルを含むコミットで README を書き直して **コミットに含める**。`.githooks/post-commit` が、パス指定のコミットでインデックスに残る古い README をそろえる。有効にするには `git config core.hooksPath .githooks`（このリポジトリでは有効にしてある）
- そのため、バックエンドが tasks.md・roadmap.md をコミットすると、`README.md` もそのコミットに入る（想定どおり）。README の進捗の区間は手で書き換えない
- これらのファイルはアプリ担当のもの。ただし `docs/roadmap.md` の「MVP：リリース準備（バックエンド）」のチェックボックスは、バックエンドが付けてよい

## ユーザーとのやり取りで決まったこと（仕様に反映済み）
- 回答は日本語で行う
- MVPはコア機能＋共有機能。写真は扱わず、テキストのメモのみ。カレンダーは植物ごと
- 権限はオーナー／編集者／閲覧者。複数の世帯（自宅・実家・友人の家など）に所属できる
- 次回の予定は「実際に作業した日」を起点に計算する
- 「やるべきこと」と同じくらい「今日はやらない方がよいこと」を示すのが大事。条件つき（「もし〜なら〜」）の判断はユーザーに委ねる
- スキップしたタスクは未完了のまま、次の確認日（初期値は翌日）に再び表示する
- 通知はまとめて送る（多すぎる通知は避ける）。即時通知のニーズは、リリース後に検討する
- オフライン時の記録の一時保存は、今後のスプリントに回す
- 天気連動の助言はフェーズ2。ただし植物マスタと置き場所の項目は、MVPで用意する
- 技術：React Native（Expo）／Go＋PostgreSQL／Firebase Auth＋FCM／WebSocket（詳細は `.kiro/steering/tech.md`）

## 開発ログ
- リリース後に回す課題（直近で重要度の高くないもの）は `docs/backlog.md` に追加する。1st スプリントは MVP のリリースを優先する
- 設計や運用の判断は、背景と理由とあわせて `docs/decisions/` に1件1ファイルで残す（一覧は `docs/decisions/README.md`）
- 実装中に新しい判断（ライブラリの選定、構成の変更など）をしたら、記録を追加する
- ユーザーの技術的な質問と答えは、`docs/learning/` に話題ごとにまとめる（一覧は `docs/learning/README.md`）

## 環境
- リモート：https://github.com/ch00z00/uchinokusa.git（ブランチ `main`）
- ローカルのパス：`/Users/Yusuke1/choozoo/uchinokusa`
- 開発は VSCode 上の Claude Code で行う予定
