# ロードマップ

MVP の仕上げと、MVP のあとのフェーズのチェックリスト（tasks.md にないもの）。README の進捗は、ここと `.kiro/specs/household-plant-care-mvp/tasks.md` のチェックボックスの数から計算する（`scripts/update-progress.mjs`）。期間は `docs/progress/schedule.json`。

- 各フェーズの項目は、見込みの粒度（2026-11-23 時点）。フェーズを始めるときに仕様（要件・設計・タスク）を作り、その `tasks.md` から数えるように `schedule.json` を切り替える
- 見出し（`## `）の名前は `schedule.json` の `section` と同じにする。変えるときは両方を変える。小見出し（`### `）の下の項目は、その上の `## ` のフェーズとして数える
- 2026-12-07：Apple Developer Program が有料なので、MVP のリリース（TestFlight で家族に配る）は見送り、Phase 5 でまとめてリリースする。本番の環境（費用がかかる）と、Apple が要る tasks.md の 14.4・15.3・18.2 も Phase 5 へ移した（14.4・15.3・18.2 は tasks.md のまま、Phase 5 として数える）
- MVP の対象外とした機能の出どころは `.kiro/steering/product.md` の「今後の構想」と、`requirements.md` の「MVPの対象外」

## MVP：仕上げ（バックエンド）
- [x] 植え替えの時期の既定のルールを、出典を確かめて見直す（夏は避けなくてよい、というユーザーの指摘。2026-11-23）

## Phase 2：天気の助言
- 仕様とタスクは [.kiro/specs/weather-advice/](../.kiro/specs/weather-advice/)。進捗は、そこの tasks.md のタスクから数える（保留のタスク 4.2・4.3 は数えない）
- 世帯の位置は、地域（都道府県・市区町村）から自動で決める（[docs/decisions/0040](decisions/0040-weather-point-from-region.md)）
- 園芸の値は、出典のある暑さと風だけで始める（[docs/decisions/0041](decisions/0041-weather-rule-thresholds.md)）

## Phase 3：記録と通知の改善
- [ ] 記録と通知の改善の仕様（要件・設計・タスク）を作る
- [ ] アプリ：通信できない間の記録を端末に貯める
- [ ] 通信が戻ったときの再送と、重複の扱い（サーバー）
- [ ] アプリ：送信待ちの記録の表示
- [ ] 通知の細かい設定（即時通知など）の API
- [ ] アプリ：通知の細かい設定の画面
- [ ] 写真の保存先（Cloud Storage）と、アップロード用の署名つき URL
- [ ] 写真の API（記録・メモへの添付、削除）
- [ ] アプリ：写真の撮影・選択と送信
- [ ] アプリ：記録・メモの写真の表示
- [ ] アプリ：成長写真の比較の画面
- [ ] 写真の容量の上限と、アカウントの削除での後始末
- [ ] 通しの確認

## Phase 4：AI 機能
- [ ] AI 機能の仕様（要件・設計・タスク）を作る
- [ ] AI の API の選定と、費用の見積もり
- [ ] 写真から植物を識別する API
- [ ] アプリ：植物の登録で、写真から種類を選ぶ
- [ ] 病害虫を診断する API
- [ ] アプリ：診断の画面
- [ ] 肥料・活力剤の解説の出典を調べる
- [ ] 肥料・活力剤の解説のデータと API
- [ ] アプリ：肥料・活力剤の解説の画面
- [ ] AI の利用量の上限と監視
- [ ] 通しの確認

## Phase 5：一般公開
- [ ] 一般公開の仕様（要件・設計・タスク）を作る

### 本番の環境（バックエンド。MVP のリリース準備から移した。チェックはバックエンドも付ける）
- [ ] 本番の GCP・Firebase のプロジェクトを用意する（Apple / Google のサインイン、FCM と APNs の鍵）
- [ ] サーバーを Cloud Run に、DB を Cloud SQL（または Neon）に置き、マイグレーションを流す
- [ ] 定期ジョブ（reminders・notifications・seasons・daily-advice）を Cloud Scheduler に登録する
- [ ] 招待用ドメインと、アプリを開くための検証ファイルを Firebase Hosting に置く
- [ ] テストとデプロイを GitHub Actions で動かす

### iOS の配布（アプリ。MVP のリリース準備から移した）
- [ ] Apple Developer Program に登録する（ユーザーの手続き）
- [ ] EAS Build で本番のビルドを作り、TestFlight で家族に配る

### 公開に向けた準備
- [ ] Android のビルドと配布
- [ ] ストアの掲載情報とスクリーンショット
- [ ] 利用規約とプライバシーポリシー
- [ ] アプリ内での園芸店の検索
- [ ] 運用の監視とアラート
- [ ] 問い合わせの窓口
- [ ] ストアの審査と公開
