# 技術設計書

> 2026-12-16 改訂：世帯の位置を、オーナーが地名の検索や現在地で設定する形から、MVP の世帯の地域（都道府県・市区町村）から自動で決める形に改めた（判断2）。位置の設定・解除と地名の検索の API をなくし、世帯の応答に天気の状態（`weatherStatus`）を加えた。

## 概要
**目的**：世帯の位置の天気予報、植物の種類の性質（植物マスタ）、置き場所の環境を組み合わせて、今日やること一覧に「今日は水やり不要」「窓際から離して」「もし〜なら〜する」といった助言を添える。あわせて、今日の天気を一覧に表示する。

**利用者**：世帯のオーナーが MVP の世帯の地域（都道府県・市区町村）を入れると、その地域の天気を自動で使う。メンバー全員が、今日やること一覧で天気と助言を見て、完了・スキップ・見送りを判断する。

**位置づけ**：MVP（`household-plant-care-mvp`）の**拡張**である。MVP の設計の判断3（助言プロバイダと提案テーブル）、日次の助言のジョブ（`AdvisorDailyJob`）、変更の通知（判断1）は、フェーズ2のために先に用意したものであり、本設計はそれらに乗せる。新しく加えるのは、世帯の地域から決める位置、天気の提供元のアダプター、予報の保存、天気の取得のジョブ、天気の助言のプロバイダである。

### ゴール
- 世帯の位置（市区町村ほどの粗さ）を、世帯の地域から自動で決める。天気のための設定の操作や、端末の位置情報は使わない
- 天気予報を定期的に取って保存し、今日やること一覧を開くときには外部のサービスを呼ばない
- 天気の助言を、MVP の提案の流れ（保存・表示・見送り・記録・リアルタイム同期）を変えずに、プロバイダを1つ加えることで実現する
- 天気の提供元を、助言の処理と保存した予報の形を変えずに差し替えられる
- 助言のしきい値（園芸の値）を、出典つきで1か所にまとめる。出典のない値を使う助言は出さない

### 対象外
- 天気を理由にしたプッシュ通知
- 時間ごとの予報にもとづく助言（日ごとの予報だけを使う）
- 肥料・植え替えの時期の、天気による調整
- 室内の温度・湿度の実測
- 過去の天気の履歴の表示
- 園芸の値の具体的な数値（タスクの1つとして出典を調べて決める。本設計では、どの値が要るかと、値の持ち方だけを決める）

## アーキテクチャ

### 既存の構成との関係
| 既存の仕組み | 本機能での使い方 |
|---|---|
| 世帯の作成・変更（`HouseholdService`、MVP 要件7-5 の地域） | 地域が変わったら、地域から世帯の位置を引く（`HouseholdPlaceResolver`）。位置の引き当ては世帯の保存を失敗させない |
| `advisor.Advisor` とレジストリ | 天気の助言のプロバイダ `WeatherAdvisor`（`weather.v1`）を登録する |
| `advisor.Subject` | その世帯の今日・明日の予報（`Forecast`）を加える |
| `SuggestionService.Evaluate` | 撤回の範囲を広げる。日次・天気の更新のきっかけでは、そのプロバイダの、その植物への「今日の」未回答の提案のうち、今回返さなかったものを撤回する |
| `suggestions` テーブルと `dedupe_key` | キーに日付を入れて、「見送ったらその日は再び出さない」「翌日は作り直す」を、既存の重複防止のまま実現する |
| `DailyAdvice` ジョブ（`daily-advice`） | 天気のプロバイダが `daily` をきっかけに持つので、日が変わったら保存済みの予報で作り直す（天気の提供元が使えない日も動く） |
| ジョブの仕組み（`job.Runner`、`/internal/jobs/{name}`） | 天気の取得のジョブ `weather-fetch` を加える。引き直しを待っている世帯の位置も、このジョブで引く |
| 変更の通知（`pg_notify` → WebSocket） | 提案の変更は既存の `suggestion` のイベントで届く。予報の更新には、世帯ごとの `weather` のイベントを加える。天気の状態の変化は、既存の `household` のイベントで届く |
| 今日やること一覧（`GET /households/{hid}/today`） | 項目を追加する：今日の天気（`weather`）と、タスクに結びつかない助言（`plantAdvice`） |

### 全体構成

```mermaid
graph TB
    subgraph Client[uchinokusa アプリ]
        HHForm[世帯の地域の編集と 天気の状態の表示]
        Today[今日やること一覧 天気と助言]
    end

    subgraph API[uchinokusa API]
        HS[HouseholdService 既存]
        Resolver[HouseholdPlaceResolver]
        TodayQ[TodayQuery]
        WJob[WeatherFetchJob]
        DJob[DailyAdvice ジョブ]
        SS[SuggestionService]
        WA[WeatherAdvisor weather.v1]
        Rules[WeatherRules 園芸の値と出典]
        WP[WeatherProvider インターフェース]
        OM[openmeteo アダプター]
    end

    DB[(PostgreSQL households weather_forecasts suggestions)]
    OMAPI[Open-Meteo Forecast API]
    GEO[Open-Meteo Geocoding API]
    SCH[Cloud Scheduler]

    HHForm -->|POST PATCH households 地域| HS
    HS --> DB
    HS -->|地域が変わったら| Resolver
    Resolver -->|都道府県と市区町村から位置を引く| WP
    Resolver --> DB
    Resolver -->|位置が決まった直後に取得| WJob
    SCH --> WJob
    SCH --> DJob
    WJob -->|引き直しを待つ世帯| Resolver
    WJob --> WP
    WP --> OM
    OM --> OMAPI
    OM --> GEO
    WJob --> DB
    WJob -->|予報が変わった世帯| SS
    DJob --> SS
    SS --> WA
    WA --> Rules
    SS --> DB
    Today --> TodayQ
    TodayQ --> DB
```

**構成の考え方**
- **予報は地点ごとに保存する**：世帯の位置は粗く丸める（後述）ので、近くの世帯は同じ地点になる。予報を地点ごとに1つ持てば、取得も保存も地点の数だけで済む（要件2-5）。
- **外部のサービスはジョブからだけ呼ぶ**：今日やること一覧は、保存済みの予報と提案を読むだけにする（要件9-2）。例外は、世帯の地域が変わったときの、位置の引き当てとその直後の1回の取得（要件1-1・2-2）である。
- **提供元はアダプターに閉じ込める**：アプリもドメインも Open-Meteo を知らない。地域から位置を引く規則（提供元の地名のデータのくせに合わせた規則）もアダプターに置き、提供元を差し替えてもアプリと助言の処理を変えずに済むようにする（要件2-8）。

### 技術の整合
- 新しいライブラリは使わない。Open-Meteo の呼び出しは標準の `net/http` と `encoding/json` で書く（キーが要らず、手書きでも小さい）。
- アプリには新しいライブラリが要らない。端末の位置情報は読まない（要件1-3）。
- テストは、Open-Meteo を `httptest.Server` で置き換える。結合テストは既存の testcontainers の PostgreSQL を使う。

### 重要な設計判断

#### 判断1：天気の提供元は Open-Meteo とし、`WeatherProvider` のインターフェースの後ろに置く
- **背景**：無料で、助言に要る項目（降水量・降水確率・湿度・日差し・風）がそろい、地名から座標を引ける（世帯の地域から位置を決めるため）提供元が要る。一方で、Open-Meteo の無料の枠は商用でない使い方に限られ、海外に広げるときには Google の Weather API なども候補になる（要件の「対象外」）。
- **代替案**：MET Norway（商用でも無料だが、人による規約の同意と連絡先つきの User-Agent が要り、地名の検索がない）、OpenWeatherMap（カードの登録が要る）、Apple WeatherKit（Apple Developer Program が前提）、気象庁の JSON（正式な API ではない）。比べた結果は `docs/decisions/0039` に残す。
- **採用**：Open-Meteo の Forecast API と Geocoding API を使う。`app.WeatherProvider`（予報の取得と、地域から位置を引く処理）のインターフェースを定め、`internal/adapter/openmeteo` が実装する。保存する予報は、提供元によらない `domain.WeatherDay` の形にし、提供元の名前は記録だけする。
- **理由**：キーも登録も要らず、ローカルの開発とテストがすぐ始められる。差し替えはアダプターの追加と、`main.go` での組み替えで済む。
- **トレードオフ**：提供元によって取れる項目が違う（例：降水確率がない）。`domain.WeatherDay` の項目は「なければ nil」とし、項目がない助言は出さない。
- **公開の前の確認**：Open-Meteo は「個人または非営利の、サブスクリプションも広告もないアプリ」を商用でない使い方の例に挙げている。Phase 5 で公開する前に、利用条件を確かめ直す（必要なら問い合わせる）。日本の予報には気象庁のモデルが使われるため、気象庁の利用規約もあわせて確かめる。

#### 判断2：世帯の位置は、MVP の世帯の地域（都道府県・市区町村）から自動で決め、0.1度（約10km）に丸めて保存する。予報は丸めた地点ごとに持つ
- **背景**：天気には市区町村ほどの位置で足り、正確な位置は保存したくない（要件1-3）。近くの世帯の取得もまとめたい（要件2-5）。世帯には、MVP で利用者が入れた地域（都道府県・市区町村）がすでにある。
- **代替案**：(a) 正確な座標を保存する、(b) 都道府県・市区町村の文字列から座標を引く（MVP の地域の項目を使う）、(c) 0.01度（約1km）に丸める、(d) 地域とは別に、オーナーが地名の検索または端末の現在地で位置を設定する（2026-12-15 の初版で採用した案）
- **採用**：(b)。世帯の作成・地域の変更のときに、サーバーが都道府県と市区町村から、天気の提供元の地名のデータで座標を引き、0.1度単位に丸めて保存する。天気を使うかどうかの設定は設けず、市区町村まで入っている世帯は自動で天気を使う。予報は丸めた地点（`grid_lat`、`grid_lon`）をキーに保存し、世帯は自分の地点の予報を読む。
- **(d) から (b) に改めた理由**（2026-12-16、ユーザーと決定）：
  - 世帯の地域とは別の地点の天気を使う場面は、まずない。
  - 地域は利用者がすでに入れた情報で、それを粗い座標に変えるだけなので、自動で使っても利用者が困ることはない。天気の提案は1件ずつ見送れる。
  - 設定の画面・地名の検索・端末の位置情報の許可がすべて要らなくなり、アプリが端末の位置を一切読まなくなる。
  - 初版で (b) を見送った理由（地域は任意の自由入力で、表記がそろわない）は、都道府県を一覧から選ぶ形（MVP、2026-11-17）と、提供元の地名のデータへの合わせ方の規則（「openmeteo」の項）で補う。見つからない市区町村は「見つからない」と状態で示し、利用者が書き方を直せるようにする。
- **0.1度の理由**：0.1度は緯度でおよそ11km、日本の経度でおよそ9kmで、市区町村ほどの粗さにあたる。日本の予報のモデル（気象庁 MSM、約5km）と比べても、助言の判断（雨か・寒いか）に影響しない。0.01度（約1km）では、地名のデータの代表点に寄りすぎるうえ、粗くする意味が薄れる。
- **トレードオフ**：
  - 市区町村の代表点の天気なので、広い市町村や山と平地の境目では、実際の天気とずれることがある。助言は判断材料であり、ユーザーが最終的に決める前提なので受け入れる。
  - 政令指定都市の区（例：横浜市港北区）は、提供元の地名のデータに区がないことがあり、市の代表点になる。0.1度の粗さでは、助言への影響は小さい。
  - 地名のデータに市区町村がない・表記が違う場合は「見つからない」になる。状態で示し、書き方を直せば見つかるようにする。
- **MVP の地域との関係**：地域の文字列（都道府県・市区町村）が主の情報であり、世帯の位置は地域から引いた従の情報である。位置は地域が変わるたびに引き直し、地域を消せば位置も消す。表示用の地名は地域からつくり（例：「東京都 世田谷区」）、位置の項目には持たない。位置の引き当ての失敗で、地域の保存を失敗させない。

#### 判断3：天気の助言は「今日の日付つきの提案」として作り、予報が変わるたびに作り直して、古いものを撤回する
- **背景**：予報は1日に何度か変わる。助言は今日だけ有効で（要件7-7）、見送ったらその日は再び出さず（要件7-6）、予報が変われば家族の画面に反映する（要件7-8）。
- **代替案**：(a) 天気の助言を保存せず、今日やること一覧を返すときにその場で計算する、(b) 天気の助言用の別のテーブルを作る
- **採用**：
  - 重複防止のキーを `weather:{規則のID}:{植物のID}:{タスクのID または -}:{日付}` にし、有効期間を今日の1日だけにする。
  - 見送ると、既存の仕組みで同じキーは二度と作られないので、その日は再び出ない。翌日は日付が変わるので、新しく作られる。
  - 撤回の範囲を広げる。`daily` と新しいきっかけ `weather_updated` では、そのプロバイダの、その植物への「今日の」未回答の提案のうち、今回返さなかったものを撤回する（状態を `expired` にする）。撤回した提案が、のちの評価でまた返されたら、既存の仕組みで未回答に戻る。
- **理由**：(a) では、見送りの記録（要件7-6・19-6）と、提案ごとの対応の記録が残らない。(b) では、MVP の表示・見送り・記録の流れを作り直すことになる（要件19-5に反する）。採用した方法では、既存のテーブルと流れをそのまま使える。
- **トレードオフ**：予報が変わるたびに提案の行の更新が起き、`suggestion` の変更通知が増える。天気の取得は1日に数回で、植物の数も世帯あたり数十〜数百なので、問題にならない。

## システムフロー

### 世帯の地域から位置を決める
```mermaid
sequenceDiagram
    participant App as アプリ オーナー
    participant API as uchinokusa API
    participant P as WeatherProvider
    participant DB as PostgreSQL

    App->>API: PATCH /v1/households/{hid} 地域
    API->>DB: 地域を保存 天気の状態を pending または region_incomplete にし 位置を消す
    API->>API: 位置が消えたら 世帯の天気の助言を撤回
    alt 都道府県と市区町村がそろっている
        API->>P: ResolvePlace 都道府県 市区町村 タイムアウト3秒
        alt 見つかった
            API->>DB: 0.1度に丸めて保存 active 地域が変わっていない場合だけ
            API->>P: その地点の予報を取得 タイムアウト5秒
            API->>DB: 予報を保存 weather の変更通知
            API->>API: 世帯の植物を weather_updated で評価
        else 見つからない
            API->>DB: place_not_found
        else 問い合わせられない
            Note over API: pending のまま weather-fetch で引き直す
        end
    end
    API->>DB: household の変更通知
    API-->>App: 200 世帯 weatherStatus と location
```

- 世帯の作成（`POST /households`）でも、地域がそろっていれば同じ流れで位置を引く。
- 位置を保存するときは、引き当てを始めたときの地域と、いまの地域が同じ場合だけ書く（引き当ての間に地域がまた変わったら、古い結果で上書きしない）。
- 予報の取得の失敗は、世帯の保存の失敗にしない（要件2-4）。

### 天気の取得と助言の作り直し（WeatherFetchJob）
```mermaid
flowchart TD
    A[Cloud Scheduler から weather-fetch] --> A2[引き直しを待っている世帯の位置を引く]
    A2 --> B[位置がある世帯の 地点の一覧を読む]
    B --> C[地点をまとめて提供元に問い合わせる]
    C --> D{取得できたか}
    D -->|失敗した地点| E[前の予報を残し 失敗の件数に数える]
    D -->|取得できた地点| F[地点ごとに日ごとの予報を置き換えて保存]
    F --> G{今日と明日の予報が前と変わったか}
    G -->|変わらない| H[何もしない]
    G -->|変わった| I[その地点の世帯に weather の変更通知]
    I --> J[その世帯の植物を weather_updated で評価]
    J --> K[今日の提案を保存し 返されなかった今日の提案を撤回]
    E --> L[古い予報 昨日より前 と使われない地点の予報を消す]
    H --> L
    K --> L
```

### 今日やること一覧の天気の助言
```mermaid
flowchart TD
    A[植物ごとに WeatherAdvisor を呼ぶ] --> B{世帯の位置と今日の予報があるか}
    B -->|ない| Z[提案なし]
    B -->|ある| C{置き場所があるか}
    C -->|ない| Z
    C -->|屋外| D[雨 水やり / 日差し / 寒さ 暑さ / 風 の規則]
    C -->|室内| E[湿度 水やり / 窓際の日差し / 窓際の冷え込み の規則]
    D --> F[規則ごとに しきい値と出典があるか]
    E --> F
    F -->|しきい値がない| G[その規則は使わない]
    F -->|ある| H[予報と植物マスタと置き場所で判定]
    H --> I[提案 種類 対象のタスク 理由に予報の値]
```

## 要件のトレーサビリティ

| 要件 | 概要 | 実現するコンポーネント | インターフェース |
|---|---|---|---|
| 1.1、1.2 | 地域から位置を決める・同じ名前は都道府県で区別 | HouseholdPlaceResolver、openmeteo アダプター（`ResolvePlace`） | `POST /households`、`PATCH /households/{hid}` |
| 1.3 | 丸めて保存・端末の位置は読まない | `domain.NewGridPoint`、アプリ | — |
| 1.4、1.10 | 見つからない・問い合わせられないときも地域は保存 | HouseholdPlaceResolver、WeatherFetchJob（引き直し） | `Household.weatherStatus` |
| 1.5 | 地域の変更・削除の反映 | HouseholdPlaceResolver、SuggestionService | 変更通知 |
| 1.6 | 世帯ごとの位置 | `households` の列 | — |
| 1.7、1.8 | 位置がなければ天気なし・控えめな案内 | WeatherAdvisor、TodayQuery、アプリ | `weather` がない今日の一覧、`Household.weatherStatus` |
| 1.9 | 全員が天気の状態を見られる | 既存の世帯の取得 | `Household.weatherStatus`、`Household.location` |
| 1.11 | 位置を変える操作を設けない・地域を変えられるのはオーナー | 既存の Authorizer（`ActionHouseholdManage`） | — |
| 2.1、2.4、2.6 | 定期取得・失敗時は前の予報・取得日時 | WeatherFetchJob、WeatherRepository | `POST /internal/jobs/weather-fetch` |
| 2.2 | 位置が決まった直後に取得 | HouseholdPlaceResolver | — |
| 2.3 | 保存する項目 | `domain.WeatherDay` | — |
| 2.5、2.7 | まとめて取得・利用条件 | WeatherFetchJob、openmeteo アダプター | — |
| 2.8 | 提供元の差し替え | `app.WeatherProvider` | — |
| 3.1〜3.3 | 今日の天気の表示 | TodayQuery、アプリ | `TodayList.weather` |
| 3.4 | 帰属の表示 | アプリ | — |
| 4〜6 | 雨・湿度・日差し・気温・風の助言 | WeatherAdvisor、WeatherRules | `advisor.Advisor` |
| 7.1〜7.3 | 既存の提案の流れで表示 | SuggestionService、TodayQuery、アプリ | `TodayItem.suggestions` |
| 7.4 | タスクに結びつかない助言 | TodayQuery | `TodayList.plantAdvice` |
| 7.5 | 天気を理由にスキップ | 既存のスキップ（理由 `bad_weather`） | `POST /tasks/{tid}/skips` |
| 7.6、7.7 | 見送りはその日だけ・今日だけ有効 | `dedupe_key` に日付、有効期間 | — |
| 7.8 | 予報の変化を反映 | WeatherFetchJob、撤回、変更通知 | `weather`・`suggestion` のイベント |
| 7.9 | 通知を増やさない | （送る処理を作らない） | — |
| 8.1〜8.3 | 出典つきのしきい値を1か所に | WeatherRules | — |
| 8.4 | 理由に予報の値 | WeatherAdvisor（`reasonParams`） | — |
| 9.1、9.2 | 提供元が使えなくても動く・一覧で外部を呼ばない | TodayQuery、WeatherFetchJob | — |
| 9.3、9.4 | 権限の検証・位置を公開しない | Authorizer、`Household.location` に座標を返さない | — |
| 9.5 | 項目の追加だけ | `api/openapi.yaml` | — |
| 9.6 | 日本語・i18n のキー | WeatherAdvisor（`messageKey`）、アプリ | — |
| 6.1、6.5、6.6 | 寒さの助言（冬は室内で管理する種類だけ・冬の期間は出さない） | WeatherAdvisor（`cold_outdoor`）、WeatherRules（`ColdOutdoorC`）、植物マスタ（`winter_indoor`） | `advisor.Advisor` |
| 10.1〜10.3 | 冬の期間の取り込みの警告 | WinterAdvisor、`domain.WinterSeason` | `TodayList.householdAdvice` |
| 10.4 | 植物マスタの「冬は室内で管理する」と出典 | `species.winter_indoor`、`db/seeds/species.yaml` | — |
| 10.5、11.1、11.3 | 規則ごとに世帯に1件にまとめる | SuggestionService（まとめた助言）、`suggestion_targets` | `TodayList.householdAdvice` |
| 10.6、10.7、11.2、11.4 | メンバーごとの非表示・この冬は再表示しない | SuggestionService、`advice_hides`、Authorizer（`ActionRead`） | `POST /suggestions/{sid}/dismiss` の `muteThisSeason`、`Suggestion.mutableForSeason` |
| 11.5 | 置き場所の変化で作り直す | `TriggerPlacementChanged`、PlantService、LocationService | 変更通知 |
| 11.6 | 編集画面の注意 | アプリ | `Species.winterIndoor`、`Household.winterSeason` |
| 10.8、10.9 | 通知を増やさない・理由 | WinterAdvisor（`reasonParams`）、アプリ | — |

## コンポーネントとインターフェース

### サーバーの構成（追加と変更）
```
server/internal/
├── domain/
│   ├── household.go            天気の状態、世帯の位置（地点）を加える     … 変更
│   └── weather.go              日ごとの予報、地点、予報が変わったかの判定 … 追加
├── app/
│   ├── household_place.go      地域から位置を引く（HouseholdPlaceResolver） … 追加
│   ├── household.go            作成・変更で位置を引く                  … 変更
│   ├── weather.go              WeatherProvider のインターフェース       … 追加
│   ├── suggestion.go           撤回の範囲を広げる                      … 変更
│   └── today.go                天気と、タスクに結びつかない助言を加える … 変更
├── advisor/
│   ├── advisor.go              Subject に予報、きっかけ weather_updated … 変更
│   ├── weather.go              WeatherAdvisor（weather.v1）            … 追加
│   └── weather_rules.go        園芸の値と出典（WeatherRules）           … 追加
├── adapter/
│   ├── openmeteo/              Forecast API・Geocoding API の呼び出しと、地域への合わせ方 … 追加
│   ├── postgres/weather.go     予報の保存・読み出し                    … 追加
│   └── httpapi/                世帯の天気の状態・今日の一覧の項目       … 変更
└── job/weather.go              WeatherFetchJob（weather-fetch）       … 追加
```

### ドメイン

#### 世帯の位置と天気の状態（`internal/domain`）
- **責務**：世帯の位置（丸めた地点）と、天気の状態を表す。

```go
// GridPoint は、0.1度に丸めた地点である。予報を保存するキーにもなる。
type GridPoint struct {
    Lat float64 // -90.0〜90.0、0.1刻み
    Lon float64 // -180.0〜180.0、0.1刻み
}

// NewGridPoint は、提供元が返した緯度・経度を 0.1度に丸める。範囲の外ならエラー。
func NewGridPoint(lat, lon float64) (GridPoint, error)

// WeatherStatus は、世帯の地域から位置が決まっているかである（要件1）。
type WeatherStatus string

const (
    WeatherActive           WeatherStatus = "active"            // 位置が決まり、天気を使っている
    WeatherPending          WeatherStatus = "pending"           // 地域はそろっているが、まだ引けていない（あとで引き直す）
    WeatherPlaceNotFound    WeatherStatus = "place_not_found"   // 市区町村から位置が見つからない
    WeatherRegionIncomplete WeatherStatus = "region_incomplete" // 都道府県または市区町村が未設定
)

// Region.Complete は、都道府県と市区町村がそろっているかを返す（市区町村だけでは引かない。要件1-2）。
func (r Region) Complete() bool

// Region.Label は、表示用の地名を返す（例：「東京都 世田谷区」）。
func (r Region) Label() string
```
- `Household` に `WeatherStatus` と `WeatherPoint *GridPoint`（`active` のときだけある）を加える。
- **不変条件**：`WeatherStatus` が `active` のとき、かつそのときだけ `WeatherPoint` がある。地域がそろっていなければ `region_incomplete` である。保存する緯度・経度は、常に0.1度単位である。

#### WeatherDay と Forecast（`internal/domain`）
```go
// WeatherDay は、1日分の予報である。提供元が返さない項目は nil にする。
type WeatherDay struct {
    Date                civil.Date
    WeatherCode         *int     // WMO の天気コード
    TempMaxC            *float64
    TempMinC            *float64
    PrecipitationMM     *float64 // 日の降水量
    PrecipProbabilityPc *int     // 日の最大の降水確率（%）
    HumidityMeanPc      *int     // 日の平均の相対湿度（%）
    HumidityMinPc       *int
    UVIndexMax          *float64
    ShortwaveSumMJ      *float64 // 日の日射量（MJ/m²）
    SunshineHours       *float64
    WindMaxMS           *float64 // 日の最大の風速（m/s）
    GustMaxMS           *float64 // 日の最大の瞬間風速（m/s）
}

// Forecast は、地点の予報である。
type Forecast struct {
    Point     GridPoint
    Provider  string    // 例："open-meteo"
    FetchedAt time.Time
    Days      []WeatherDay // 日付の順
}

// Day は、その日の予報を返す。なければ false。
func (f Forecast) Day(d civil.Date) (WeatherDay, bool)

// SameFrom は、from 以降の日（今日・明日）の予報が、other と同じかを返す（助言を作り直すかの判定）。
func (f Forecast) SameFrom(other Forecast, from civil.Date, days int) bool
```

### アプリケーション

#### WeatherProvider（`internal/app`）
```go
// WeatherProvider は、天気の提供元である（実装は adapter/openmeteo）。差し替えられる（要件2-8）。
type WeatherProvider interface {
    // Name は、提供元の名前である。予報に記録する（要件2-6）。
    Name() string
    // Forecasts は、地点ごとの、今日から days 日分の日ごとの予報を返す。
    // 地点ごとに成否が分かれるので、取得できなかった地点は failed に入れる。
    Forecasts(ctx context.Context, points []domain.GridPoint, days int) (got []domain.Forecast, failed []domain.GridPoint, err error)
    // ResolvePlace は、世帯の地域（都道府県・市区町村）から位置を引く。見つからなければ found が false。
    // 問い合わせられない（タイムアウト・429・5xx）ときは err を返す。地名のデータへの合わせ方は、提供元ごとに実装が持つ。
    ResolvePlace(ctx context.Context, region domain.Region) (point domain.GridPoint, found bool, err error)
}
```

#### HouseholdPlaceResolver（`internal/app`）
- **責務**：世帯の地域から位置を引き、天気の状態と位置を保存する。位置が決まった・変わった・なくなったときに、予報の取得と天気の助言の作り直し（撤回）につなぐ。
- **権限**：自分では確かめない。呼び出し元（世帯の作成・変更、ジョブ）が確かめる。地域を変えられるのは、MVP どおりオーナーだけ（`ActionHouseholdManage`、要件1-11）。

```go
// HouseholdPlaces は、世帯の地域から位置を引く（実装は HouseholdPlaceResolver）。HouseholdService が、世帯の作成・変更のあとで呼ぶ。
type HouseholdPlaces interface {
    // Resolve は、天気の状態が pending の世帯の位置を引いて保存し、保存したあとの世帯を返す（タイムアウト3秒）。
    // 引けなかった・保存しなかったときは、h をそのまま返す。エラーは返さない（要件1-4・1-10）。
    Resolve(ctx context.Context, h domain.Household) domain.Household
}

// HouseholdWeatherRepository は、引いた位置の保存先である（実装は adapter/postgres の HouseholdRepository）。
type HouseholdWeatherRepository interface {
    // SetWeatherPlace は、天気の状態と位置を保存し、household の変更を知らせる。
    // 天気の状態が pending で、地域が region（引き当てを始めたときの地域）のままの場合だけ書く。書かなければ ok が false。
    SetWeatherPlace(ctx context.Context, id uuid.UUID, region domain.Region, status domain.WeatherStatus, point *domain.GridPoint) (h domain.Household, ok bool, err error)
    // PendingWeather は、天気の状態が pending の世帯を、古い順（created_at, id）に limit 件まで返す。
    PendingWeather(ctx context.Context, limit int) ([]domain.Household, error)
}

// HouseholdPlaceResolver（HouseholdPlaces を満たす）が、天気の取得のジョブのために持つ処理（タスク 2.4）
// ResolvePending は、pending の世帯の位置を、古い順に limit 件まで引く。ここでは予報を取らない（ジョブがすぐあとにまとめて取る）。
// 世帯を読めなかった・ctx が終わったときだけ err を返す。
func (r *HouseholdPlaceResolver) ResolvePending(ctx context.Context, limit int) (PlaceSummary, error)

type PlaceSummary struct {
    Resolved int // 引いた結果（見つかった・見つからない）を保存した世帯の数
    Failed   int // 問い合わせられなかった・保存できなかった世帯の数（pending のまま）
}
```
- **2026-12-17 の実装で改めた点**（タスク 2.3）：はじめの案の `RegionChanged(ctx, householdID, region)` は、保存したあとの世帯を受け取る `Resolve(ctx, h)` にした。
  - 地域の保存と同じトランザクションで状態を `pending` か `region_incomplete` にし、位置を消す処理は、タスク 1.2 で世帯の保存先（`Update`）に入れてある。
  - `HouseholdService` は、作成・変更のあとで、天気の状態が `pending` の世帯だけを `Resolve` に渡す。前に問い合わせられず `pending` のままの世帯も、オーナーが名前を変えたときなどに引き直される。
  - 位置が決まった直後の予報の取得は 2.4 でつないだ（下の「位置が決まった直後の予報の取得」）。助言の評価と撤回は 4.1 でつなぐ。
- **地域が変わったとき**：前の位置があれば消し、世帯の天気の助言の未回答のものを撤回する（`RetractProvider`、要件1-5）。
  - 2026-12-18 の実装（タスク 4.1）：`Resolve` は、受け取った世帯に地点がなければ（地域が変わって消えた・そろわない・見つからない）、はじめに `WeatherAdvice.RetractWeatherAdvice` で撤回する。地点が決まったままの世帯（名前だけ変えた）では撤回しない。前の地点とは比べられないので（地域の保存で消える）、「いま地点がない」ことで決める
  - 地点が決まったら、予報を取った（`FetchIfMissing`）あとに、世帯の植物を `weather_updated` で評価する（`EvaluateHousehold`）。その地点の予報がすでに保存されていて変わらなければ、予報の更新では評価されないため。予報を取ったときは予報の更新でも評価されるが、重複防止のキーで提案は増えない
  - `ResolvePending`（ジョブ）でも、地点が決まった世帯を評価する（予報がまだない地点なら何も出ず、このあとの予報の更新で評価される）。pending の世帯の助言は地域を変えたときに撤回してあるので、ここでは撤回しない
- **位置が決まった直後の予報の取得**（要件2-2、タスク 2.4）：`Resolve` で `active` を保存したら、その地点の予報を `PointForecasts.FetchIfMissing` で取る（打ち切りは5秒。失敗してもログに残すだけで、世帯の保存は成功のまま）。その地点に今日の予報がすでに保存されていれば（同じ地点のほかの世帯がある、地域を変えても同じ地点になった）、取りに行かない。
  - 2026-12-17 の実装で改めた点：はじめの案は「新しい位置が前と同じ地点なら省く」だったが、地域を保存するときに前の位置を消すので、前の位置とは比べられない。代わりに「今日の予報が保存済みなら省く」にした。前と同じ地点の場合も、ほかの世帯と同じ地点の場合も、これで問い合わせが増えない（要件2-5）。
- **古い結果で上書きしない**：位置を書くときは、引き当てを始めたときの地域といまの地域が同じ場合だけ書く（`UPDATE ... WHERE region_prefecture = $ AND region_city = $`）。
- **見つからない市区町村**（`place_not_found`）は、地域が変わるまで引き直さない。合わせ方の規則を改めたときは、マイグレーションで `pending` に戻して引き直す。
- **変更通知**：天気の状態または位置が変わったら、`household` の変更通知を出す（アプリは世帯を取り直す）。

#### WeatherUpdater（`internal/app/weather_update.go`、タスク 2.4）
- **責務**：地点の予報を提供元から取って保存し、今日・明日の予報が前と変わった地点の世帯に、天気の変更を知らせる。天気の取得のジョブと、位置が決まった直後の取得の両方で使う。
- **今日**：予報の日付は日本時間なので、今日も日本時間で決める（世帯のタイムゾーンではない）。

```go
const ForecastDays = 3 // 地点ごとに取って保存する日数（今日から3日分）

type WeatherUpdate struct {
    Fetched int // 取って保存した地点の数
    Failed  int // 取れなかった・保存できなかった地点の数（前の予報が残る）
    Changed int // 今日・明日の予報が前と変わり、世帯に知らせた地点の数
}

// Update は、地点の予報を1回の呼び出しでまとめて取り（50地点ずつの分け方は提供元のアダプターが持つ）、地点ごとに置き換えて保存する。
// 保存した（DB で丸めた）予報と前の予報を SameFrom(今日, 2日) で比べ、違えば NotifyChanged で知らせる。
// 知らせるのに失敗しても、予報は保存できているので失敗に数えない。err は提供元が続けられない（ctx が終わった）ときだけ返す。
func (u *WeatherUpdater) Update(ctx context.Context, points []domain.GridPoint) (WeatherUpdate, error)
// FetchIfMissing は、地点に今日の予報が保存されていなければ取る（PointForecasts を満たす）。エラーは返さない。
func (u *WeatherUpdater) FetchIfMissing(ctx context.Context, p domain.GridPoint)
// Today は、予報の日付での今日（日本時間）である。
func (u *WeatherUpdater) Today() civil.Date
```
- `Changed` の地点の世帯（`NotifyChanged` が返す世帯の ID）の植物を、`weather_updated` で評価する（タスク 4.1。`WeatherAdvice.EvaluateHousehold`）。知らせるのに失敗した地点の世帯は評価しない（次の取得か日次の評価で作り直す）

```go
// WeatherAdvice は、天気の助言の評価と撤回である（実装は SuggestionService）。エラーは返さず、実装が記録する。
// WeatherUpdater と HouseholdPlaceResolver が使う（nil なら、評価・撤回をしない）。
type WeatherAdvice interface {
    EvaluateHousehold(ctx context.Context, householdID uuid.UUID, trigger advisor.Trigger)
    RetractWeatherAdvice(ctx context.Context, householdID uuid.UUID)
}
```

#### SuggestionService の変更（`internal/app/suggestion.go`）
- **撤回の範囲**：きっかけが `daily` または `weather_updated` のとき、プロバイダの、その植物への、有効期間が今日に始まる未回答の提案のうち、キーが今回返したものにないものを撤回する。きっかけが `task_due_changed` のときは、今までどおりタスクの範囲で撤回する。
- **新しい問い合わせ**：`SuggestionRepository.RetractForPlant(ctx, householdID, providerID, plantID, validFrom, keep)`、`RetractProvider(ctx, householdID, providerID)`（世帯の位置が消えた・変わったときに使う）、`ActivePlantIDs(ctx, householdID)`（世帯のアーカイブしていない植物、作った順）。
- **新しい処理**（タスク 4.1）：`EvaluateHousehold(ctx, householdID, trigger)` は、世帯の植物を1つずつ `Evaluate` する（きっかけのプロバイダがなければ植物を読まない）。`RetractWeatherAdvice(ctx, householdID)` は、`weather_updated` をきっかけに持つプロバイダの提案を `RetractProvider` で撤回する（天気のプロバイダの ID をサービスに書かないため）。どちらもエラーは返さず記録する
- **プロバイダに渡す予報**：`advisor.Subject.Forecast` に、世帯の地点の保存済みの予報（今日から数日分）をそのまま入れる。地点がない・予報がなければ nil。今日・明日を選ぶのはプロバイダ（`Forecast.Day(Context.Today)`）
- 撤回した提案には、既存どおり `suggestion` の `updated` の変更通知を出す。

#### TodayQuery の変更（`internal/app/today.go`）
- 今日やること一覧に、次の2つを加える。どちらも保存済みのデータを読むだけで、天気の提供元は呼ばない（要件9-2）。
  - `Weather`：世帯の地域からつくった地名（`Region.Label`）、地点の予報のうち今日の分、取得した日時、古いかどうか（取得から12時間を過ぎたら古いとする）。位置がない、または今日の予報がなければ nil（要件3-3）。
  - `PlantAdvice`：タスクに結びつかない、今日有効な提案（植物名つき）。いまは天気の助言だけがこれにあたる（要件7-4）。
- 古いとみなす12時間は、園芸の値ではなく表示の決まりなので、コードの定数にする（取得は1日に4回なので、2回続けて失敗したら古いと出る）。
- **実装**（タスク 5.1）：
  - `TodayRepository` に `Weather(ctx, householdID, today)` と `PlantAdvice(ctx, householdID, today)` を加えた。今日の天気は、世帯の地点と `weather_forecasts` の主キー（地点・日付）を JOIN して1回で読む。古いかどうかは、サービスが現在時刻で決める（`domain.ForecastStale`。ちょうど12時間はまだ古くない）
  - 「今日」は、今日やること一覧と同じ日付（アプリが送った端末の日付、なければ世帯のタイムゾーンの今日）にする。今日やることがない日にも、天気と助言を添える
  - `PlantAdvice` は、タスクに結びつかない（`task_id` がない）、今日有効な未回答の提案を、作った順に返す。タスクを作る提案（`create_task`、植え替えのプロバイダの最初の提案など）は、採用の操作がある植物の画面の提案で扱うので除く。アーカイブした植物の提案も除く

### 助言

#### WeatherAdvisor（`internal/advisor/weather.go`）
- **ID**：`weather.v1`
- **きっかけ**：`daily`、`weather_updated`（新設）
- **入力**：`Context.Subject` の世帯の位置、`Forecast`（今日・明日）、植物マスタ、置き場所、タスク
- **出力**：規則ごとに0か1件の提案。有効期間は今日だけ。理由のパラメーターに、もとにした予報の値と、しきい値を入れる（要件8-4）。
- **実装**（タスク 4.4、`advisor.Weather{Rules}`、ID は定数 `advisor.WeatherAdvisorID`）：今日の予報（`Forecast.Day(Context.Today)`）だけを見る。文言のキーは、本文が `weather.{規則のID}`（パラメーターなし。タスク 8.2 でまとめた助言にしたので `plantName` を外し、対象の植物は一覧で示す）、理由が `weather.{規則のID}.reason`。理由のパラメーターは、`cold_outdoor` が `tempMin`・`threshold`（℃、タスク 8.3）、`heat_outdoor` が `tempMax`・`threshold`（℃）、`wind_outdoor` が `windMax`・`threshold`（m/s）。数値は予報の値のまま（DB で 0.1 に丸めた値）で、表示の丸めはアプリが行う
- **登録**（タスク 4.5）：`cmd/uchinokusa/main.go` の `newAdvisors()` で、`advisor.Weather{Rules: advisor.DefaultWeatherRules}` を登録する（規則は起動時に `Validate` 済み）。プッシュ通知は送らない（要件7-9。提案の保存は通知の送信待ちに積まない）

| 規則のID | 対象 | 条件（しきい値は WeatherRules） | 種類・行動 | 対象のタスク |
|---|---|---|---|---|
| `rain_skip_watering` | 屋外 | 今日に水やりのタスクがあり、降水量 ≥ 雨の量のしきい値 | avoid・skip_today | 水やり |
| `rain_maybe` | 屋外 | 今日に水やりのタスクがあり、降水量はしきい値未満で、降水確率 ≥ 降水確率のしきい値 | conditional（もし雨が降らなかったら） | 水やり |
| `humidity_check_soil` | 室内 | 今日に水やりのタスクがあり、平均の湿度が高い・低いのしきい値を外れる | conditional（土の乾き具合を確かめてから） | 水やり |
| `sun_window` | 室内 | 窓際（`near`）・日差しを受けやすい向き・遮光なしで、日差しの強さ ≥ しきい値、かつ種類の好む光が `high` でない | do・info（窓際から離す／レースカーテン越しに） | なし |
| `sun_window_unknown` | 室内 | 窓の向き・距離・遮光のどれかが未入力で、日差しの強さ ≥ しきい値 | conditional（直射日光が当たる場所なら） | なし |
| `sun_outdoor` | 屋外 | 種類の好む光が `low`、日差しの強さ ≥ しきい値 | do・info（日陰に移す） | なし |
| `cold_outdoor` | 屋外 | 種類が「冬は室内で管理する」（`winter_indoor`）で、冬の期間ではなく、今日の最低気温 < 寒さのしきい値（2026-12-22 改訂） | do・info（室内に取り込む） | なし |
| `cold_window` | 室内 | 窓際で、今日・明日の最低気温 ≤ 窓際の冷え込みのしきい値 | conditional（夜は窓際から離す） | なし |
| `heat_outdoor` | 屋外 | 最高気温 > 暑さのしきい値 | do・info（日陰に移す・水切れに注意） | なし |
| `wind_outdoor` | 屋外 | 最大の風速（平均風速） ≥ 風のしきい値 | do・info（風の当たらない場所へ） | なし |

- **今使う規則**（タスク 3.1 の結果。`docs/decisions/0041`。タスク 8.3 で `cold_outdoor` を足した。`docs/decisions/0042`）：数値の出典が見つかったのは、`cold_outdoor`（最低気温 < 10℃）、`heat_outdoor`（35℃）と `wind_outdoor`（15 m/s）だけである。ほかの7つの規則は、しきい値を nil にして出さない。出典が見つかったら、判断の記録を足して値を入れる
- **寒さの規則を足す**（2026-12-22、ユーザーと決めた。`docs/decisions/0042`）：`cold_outdoor` を「今日の最低気温 < 10℃」で作る（タスク 8.3）。出典（米国の大学の園芸の情報）は観葉植物についての文なので、植物マスタで「冬は室内で管理する」と確かめた種類だけに出す。種類が未設定・植物マスタにない・寒さに強い種類（シェフレラなど）には出さない。冬の期間（12〜2月）は、冬の警告（WinterAdvisor）が同じ行動を毎日示すので出さない。明日の予報は見ない（出典の文は「夜の気温が下がったら」で、今日やることへの助言は今日だけ有効なため）
- **値のない規則は作らない**（2026-12-19、ユーザーと決めた）：値のない規則は本番で動かず、出典の書き方（「土や様子を見て判断する」）によっては規則の形も変わるため、出典が見つかるまで作らない。タスク 4.2（水やり）・4.3（日差し）と、4.4 の寒さの2つの規則（`cold_outdoor`・`cold_window`）は保留にする（`cold_outdoor` は 2026-12-22 に出典が見つかり、タスク 8.3 で作る。`cold_window` は保留のまま）。表と WeatherRules の項目は、出典が見つかったときのために残す
- **暑さは「>」**：出典の「35℃を超える」に合わせ、ほかの規則（「≥」）と違って、しきい値ちょうどでは出さない
- **風は平均風速**：出典（気象庁の予報用語）が平均風速の区分なので、瞬間風速（`GustMaxMS`）ではなく、予報の最大の風速（`WindMaxMS`）と比べる

- **出さない場合**：置き場所が未設定（要件4-5）、規則のしきい値または出典がない（要件8-2）、予報に必要な項目がない（判断1のトレードオフ）、種類が「冬は室内で管理する」と確かめられていない、または冬の期間である（`cold_outdoor`、要件6-5・6-6）。
- **外の雨と室内**：室内の植物には、外の降水を理由にした `avoid` を作らない（要件4-4）。
- **水やりの傾向**（要件4-6）：`humidity_check_soil` の湿度の上下のしきい値を、植物マスタの水やりの傾向（`less`／`moderate`／`more`）ごとに持てるようにする。値と出典がなければ、傾向によらない値を使う。
- **日差しを受けやすい向き**：南・南東・南西・西（北半球）。南半球では北・北東・北西・西にする（MVP の `Hemisphere` を使う）。この向きの決め方も、WeatherRules に出典とともに持つ。日差しの規則は出典が見つかるまで使わないので（0041）、向きの項目は、日差しの値を入れるときに足す。

#### WinterAdvisor（`internal/advisor/winter.go`、2026-12-22 追加・12-23 改訂、要件10）
- **ID**：`winter.v1`。天気の予報を使わないので、WeatherAdvisor とは分ける（世帯の地域が未設定・予報が取れない世帯にも出すため）
- **きっかけ**：`daily` と `placement_changed`（新設。下の「置き場所の変化」）
- **規則**（`winter_indoor`、ひとつだけ）：今日が冬の期間で、置き場所が屋外で、種類が「冬は室内で管理する」（`Species.WinterIndoor` が true）なら、その植物をあてはまる植物とする。まとめ方は下の「まとめた助言」で、1件の提案にする
  - 種類・行動：do・info（冬は室内に取り込む）。対象のタスクはない
  - 文言のキーは `winter.winter_indoor`、理由は `winter.winter_indoor.reason`（パラメーター `seasonStart`・`seasonEnd`、月の数字）。植物名は文言に入れず、アプリが対象の植物の一覧で示す
- **冬の期間**（`domain.WinterSeason(today, hemisphere) (start, end civil.Date, ok bool)`）：北半球は12月1日〜2月末日（気象庁「時に関する用語」の「冬：12月から２月までの期間。」）、南半球は6月1日〜8月31日（北半球の定義を半年ずらしたもので、出典の値ではなく暦の読み替え）。世帯の半球は MVP の `Hemisphere` を使う
- **冬の期間の寒さの規則**：WeatherAdvisor の `cold_outdoor` は、冬の期間は出さない（要件6-6）
- **タスク 8.4 の作り**（2026-12-25）：`advisor.Winter`（`internal/advisor/winter.go`）。きっかけは `daily` だけ（`placement_changed` は 8.6 で足した）。`weather_updated` では呼ばれないので、予報の更新や世帯の地点の変化で冬の警告は撤回されない。屋外・種類の `WinterIndoor` が true・冬の期間、のすべてで、まとめの鍵 `winter:winter_indoor` の提案を返す。理由のパラメーターは `seasonStart`・`seasonEnd`（月の数字。北半球は 12 と 2、南半球は 6 と 8）。`cmd/uchinokusa` の `newAdvisors` に登録し、日次の助言のジョブ（世帯ごと）で呼ぶ。見送りは 8.2 のメンバーごとの非表示（今日まで）で、翌日は新しい1件になるので、また出る
- **世帯の応答の winterSeason**（タスク 8.4）：`domain.Household.WinterSeasonAt(now)`（世帯のタイムゾーンの今日で `WinterSeason` を判定）。HTTP 層は `httpapi.Deps.Now`（未指定なら `time.Now`）の時計で、世帯の応答（一覧・作成・変更・招待の参加）を作るときに計算する。世帯の応答を返すサービスが複数あるので、サービスごとに時計を持たせず、応答を作るところで1か所にした
- **タスク 8.3 の作り**（2026-12-25）：`domain.WinterSeason` は MVP の `SeasonOf`（北半球は12〜2月、南半球は6〜8月が冬）で冬かを決め、冬の最初と最後の日を返す（2月の末日は3月1日の前の日として、うるう年を暦に任せる。半球が未設定なら北半球）。`cold_outdoor` は、屋外・種類の `WinterIndoor` が true（nil と false は出さない）・今日の最低気温 < `ColdOutdoorC`・冬の期間ではない、のすべてで出す。まとめの鍵は `weather:cold_outdoor`。同じ日に暑さ・風と並ぶときは、設計の表の順（寒さ・暑さ・風）に返す。WeatherRules の `ColdMarginC`（使っていなかった余裕）は `ColdOutdoorC`（気温の範囲で検証）に置き換えた

#### まとめた助言（`internal/app/suggestion.go`、2026-12-23 追加、要件11-1・11-3）
- **対象**：タスクに結びつかない屋外の規則（`heat_outdoor`・`wind_outdoor`・`cold_outdoor`・`winter_indoor`）。プロバイダは、これまでどおり植物ごとに提案を返し、提案に**まとめの鍵**（`GroupKey`、例 `weather:heat_outdoor`・`winter:winter_indoor`）をつける。鍵のない提案（植え替え、タスクへの助言）は、これまでどおり植物ごとに保存する
- **保存**：SuggestionService が、同じ鍵の提案を、世帯に1件（`plant_id` は空、重複防止のキーは `{まとめの鍵}:{日付}`）にまとめ、あてはまる植物を `suggestion_targets` に入れる。理由のパラメーター（予報の値・しきい値・冬の期間）は世帯で同じなので、1件に1つ持つ
- **作り直し**：まとめの鍵を持つプロバイダは、きっかけが1つの植物の変化でも、世帯の全部の植物で評価する（`EvaluateHousehold`）。その日の1件を残したまま、あてはまる植物を入れ替える。あてはまる植物がなくなったら、1件を撤回する（`expired`）。植物が変わったら `suggestion` の変更通知を送る
- **世帯の状態は「見送り」にしない**：まとめた提案の `status` は `pending` か `expired` だけで、見送りはメンバーごとの非表示で表す（下）。このため、「見送った提案は作り直さない」の決まり（`ON CONFLICT ... WHERE status='expired'`）とぶつからない
- **今日やること一覧**：まとめた提案は `TodayList.householdAdvice` で返す（`plantAdvice` からは除く）。対象の植物から、アーカイブした植物と、**一覧を読むメンバー**が非表示にした植物を除く。植物が残らない提案は返さない

#### メンバーごとの非表示（`internal/app/suggestion.go`、2026-12-23 追加、要件10-6・10-7・11-2〜11-4）
- **非表示**：まとめた提案の見送り（`POST /suggestions/{sid}/dismiss`）は、提案の状態を変えず、見送ったメンバーについて、その時点の対象の植物を `advice_hides` に（メンバー、植物、まとめの鍵、非表示の最後の日 = 今日）で書く。ほかのメンバーの画面は変わらない
- **この冬は再表示しない**：要求の本文 `{ "muteThisSeason": true }` なら、非表示の最後の日を、その冬の最後の日にする。受け付けるのは冬の警告（`winter:winter_indoor`）だけで、ほかの提案に true を送ると `422 validation_failed`（`fields.muteThisSeason = invalid`）。すでに行があれば、最後の日を遅いほうにする（タスク 8.5 で、はじめの案の `400 mute_not_supported` から改めた。入力の内容の誤りは 422 にそろえ、採用の `date` と同じ返し方にするため。新しいエラーコードも作らない）
- **植物ごとに持つ理由**：同じ日に対象の植物が増えたら、増えた植物だけが見送ったメンバーにも出て、減ったときは何も出ない（要件11-3）。次の冬は、最後の日を過ぎているので、また出る
- **権限**：まとめた提案の非表示は、閲覧者を含む世帯の全員ができる（タスク 8.2 で、はじめの案の新しい操作 `ActionAdviceHide` は作らず、同じ範囲の `ActionRead` を使った）。権限の判定は、`muteThisSeason` の検証より先に行う。世帯の記録もほかのメンバーの画面も変えないため。まとめない提案（植え替え・タスクへの助言）の見送りは、これまでどおり編集者以上で、世帯で1つの状態
- **応答**：見送った提案（`Suggestion`。`status` は `pending` のまま）を返す（タスク 8.2 で、はじめの案の「非表示を除いた対象の植物」は返さないことにした。見送りの応答の型を変えないため。アプリは変更通知か一覧の取り直しで表示をそろえる）
- **タスク 8.5 の作り**（2026-12-25）：`domain.GroupWinterIndoor`・`Suggestion.MutableForSeason()`（冬の警告なら true）・`DismissInput{MuteThisSeason}`。`SuggestionService.Dismiss` は、`muteThisSeason` なら、世帯の半球（`SuggestionRepository.HemisphereOf`）と今日から `WinterSeason` で冬の最後の日を決め、`Hide` の最後の日にする（冬でない日は、備えとして今日まで）。HTTP は本文を任意で受け取り、応答の `Suggestion.mutableForSeason` を返す
- **変更通知**：世帯に `suggestion` の変更通知を送る。ほかのメンバーは取り直しても表示が変わらず、見送ったメンバーのほかの端末は表示がそろう
- **取り消し**：再表示しないを取り消す操作は作らない（次の冬に戻るため。必要になれば backlog）
- 応答の `Suggestion` に `mutableForSeason: boolean` を加える（冬の警告なら true）。アプリは true のときだけ「確認したので、この冬は再表示しない」のチェックボックスを出す

#### 置き場所の変化（2026-12-23 追加、要件11-5）
- **きっかけ** `TriggerPlacementChanged = "placement_changed"` を足す。WeatherAdvisor と WinterAdvisor が受け取る
- **呼ぶところ**：植物の登録（置き場所つき）、植物の変更で置き場所か種類が変わったとき、アーカイブ・アーカイブから戻したとき、置き場所の変更で室内・屋外が変わったとき。いずれも保存のあとに、世帯をまとめて評価する（これまでの登録時の評価と同じく、評価の失敗は記録だけして、保存の応答は失敗にしない）
- **天気の助言**：置き場所の変化でも、保存済みの予報で作り直す（天気の提供元は呼ばない）
- **タスク 8.6 の作り**（2026-12-25）：
  - `advisor.TriggerPlacementChanged` を足し、`Weather` と `Winter` の `Triggers` に加えた
  - `AdviceEvaluator` に `EvaluateHousehold` を足した。`PlantService` と `LocationService`（`NewLocationService` の引数が増えた）が、保存に成功したあとで呼ぶ。保存に失敗したら呼ばない
  - 呼ぶとき：
    - 植物の登録で置き場所がある
    - 植物の変更で置き場所か種類を送った
    - アーカイブ・アーカイブから戻した
    - 置き場所の変更で室内・屋外を送った
    - 送った値が前と同じでも作り直しの結果は変わらないので、前の値とは比べない（比べるには変更の前に読み直す必要がある）
  - **はじめの案に足したきっかけ**：植物の削除と置き場所の削除。消した植物がまとめた助言のただ1つの対象だと、助言が対象なしで残るため。置き場所を消すと、そこにあった植物は置き場所未設定になり、屋外でなくなるため
  - 撤回（`retract`）：`placement_changed` でも、日次と同じく、その植物への今日の天気の助言のうち今回出さなかったものを撤回する（室内に戻した植物の、雨の日の水やりの見送りなどを残さない）
  - **応答の時間**：植物200株の世帯で、植物の置き場所の変更は p95 約 0.7 秒（`perf` の `TestAPI_PlacementChangeTime`。目標 1 秒）。世帯の植物を1株ずつ読む（日次のジョブと同じ評価）ためで、改善は backlog

#### 編集画面の注意（アプリ、2026-12-23 追加、要件11-6）
- 種類の応答に `winterIndoor?: boolean`、世帯の応答に `winterSeason: boolean`（世帯のタイムゾーンの今日が冬の期間か）を加える
- アプリは、植物の編集・登録で、`winterSeason` が true で、種類の `winterIndoor` が true で、屋外の置き場所を選んだとき、保存の前に注意を出す。保存は止めない

#### WeatherRules（`internal/advisor/weather_rules.go`）
- **責務**：天気の助言に使う園芸の値を、出典つきで1か所にまとめる（要件8-1・8-3）。

```go
// Threshold は、園芸の値である。Sources が空の値は使わない（要件8-2）。
type Threshold struct {
    Value   float64
    Unit    string   // "mm"、"%"、"℃"、"m/s" など
    Sources []Source // 出典（名前・URL・確かめた日）
    Note    string   // 値をどう読み取ったか
}

type Source struct {
    Title     string
    URL       string
    CheckedOn civil.Date
}

// WeatherRules は、規則ごとのしきい値である。nil の規則は使わない。
type WeatherRules struct {
    RainSkipMM          *Threshold // 屋外の水やりを不要とする日の降水量
    RainMaybeProbPc     *Threshold // 雨の可能性があるとする降水確率
    HumidityHighPc      map[domain.WaterTendency]*Threshold // 土が乾きにくいとする湿度（"" は傾向によらない値）
    HumidityLowPc       map[domain.WaterTendency]*Threshold // 土が乾きやすいとする湿度
    StrongSun           *Threshold // 葉焼けに注意する日差しの強さ（UV 指数または日射量。どちらを使うかも出典で決める）
    ColdOutdoorC        *Threshold // 屋外の植物を室内に取り込む最低気温（「<」で比べる。0042。はじめの案の ColdMarginC（種類の最低温度に対する余裕）から改めた）
    WindowColdC         *Threshold // 窓際が冷え込むとする外の最低気温
    HeatC               *Threshold // 屋外で暑さに注意する最高気温
    WindMS              *Threshold // 屋外で風に注意する最大の風速（平均風速。0041）
}

// DefaultWeatherRules は、出典を調べて決めた値である。値ごとに出典を docs/decisions に残す。
var DefaultWeatherRules WeatherRules

// Validate は、出典のない値・単位の誤り・ありえない値を見つける。起動時とテストで確かめる。
func (r WeatherRules) Validate() error
```
- **Validate が確かめること**（値の入った規則ごと。見つかった問題はまとめて返す）：出典が1つ以上あること、出典の URL が `https://` で始まり、題名と確かめた日があること、読み取り方（`Note`）があること、単位が規則に合うこと（日差しは UV 指数か日射量、ほかは1つ）、値が単位として成り立つ範囲にあること（% は 0〜100、気温は -50〜60℃、それ以外は 0 以上。NaN・無限大は誤り）。湿度の鍵は、水やりの傾向か `""` だけにし、値が nil の鍵は誤りにする（鍵を消せばよいため）
- **起動時**：`serve` は、DB につなぐ前に `DefaultWeatherRules.Validate()` を呼び、誤りがあれば起動しない
- **値の決め方**：値はタスク「園芸の値の出典を調べる」で決め、判断の記録（`docs/decisions`）に出典と読み取り方を残す。AI の知識では決めない。出典が見つからない規則は nil のままにし、その規則の助言は出さない。
- **テスト**：テストでは、仮の値を入れた `WeatherRules` を渡して規則の動きを確かめる。本番の値（`DefaultWeatherRules`）のテストは、出典があること（`Validate`）だけを確かめる。

### アダプター

#### openmeteo（`internal/adapter/openmeteo`）
- **Forecast**：`GET https://api.open-meteo.com/v1/forecast`
  - `latitude`・`longitude` はカンマ区切りで、複数の地点をまとめる（1回あたり最大50地点）
  - `daily`：`weather_code`、`temperature_2m_max`、`temperature_2m_min`、`precipitation_sum`、`precipitation_probability_max`、`relative_humidity_2m_mean`、`relative_humidity_2m_min`、`uv_index_max`、`shortwave_radiation_sum`、`sunshine_duration`、`wind_speed_10m_max`、`wind_gusts_10m_max`
  - `timezone`：世帯のタイムゾーン（地点ごと。いまは `Asia/Tokyo`）
  - `forecast_days=3`、`wind_speed_unit=ms`
  - `sunshine_duration`（秒）は時間に直す。百分率（降水確率・湿度）は整数に丸め、0〜100 の外の値は使わない
  - **応答の形**（2026-12-17 に実際の応答で確かめた）：
    - 複数の地点では地点ごとの配列が返り、2つめ以降に `location_id`（問い合わせた順の番号）がつく。1地点だけのときは、配列ではなくオブジェクトが返る。
    - 応答の `latitude`・`longitude` は提供元の格子に寄せた座標（139.7 → 139.6875 など）で、問い合わせた座標と一致しない。地点との対応は `location_id` でとる。
    - 項目の値は日付の配列と同じ長さの配列で、値がない日は `null` になる。返されない項目と `null` は nil にする。
    - エラーは `{"error":true,"reason":"..."}` と 4xx・5xx で返る。
  - **失敗の分け方**：問い合わせの失敗（429・5xx・4xx・タイムアウト・JSON でない・地点の数や `location_id` が合わない）は、その問い合わせの地点をすべて `failed` にする。日付が読めない・値の数が日付と合わない地点は、その地点だけを `failed` にする。`err` は ctx が終わったときだけ返す。
- **Geocoding**（`ResolvePlace`）：`GET https://geocoding-api.open-meteo.com/v1/search?name=&count=20&language=ja&countryCode=JP`
  - 返す項目のうち `name`、`admin1`（都道府県）、`admin2`（市区町村・郡）、`feature_code`、`population`、`latitude`、`longitude` を使う
  - **合わせ方の規則**（2026-12-16 に実際の応答で確かめた）：
    1. `admin1` が世帯の都道府県と一致し、人の住む場所（`feature_code` が `PPL` で始まる）である候補だけを使う（「世田谷」の検索で、同じ区の「世田谷公園」（`PRK`）も返るため。2026-12-17 に確かめて足した）。`language=ja` の `admin1` は「東京都」「北海道」「京都府」のように接尾辞つきで、アプリの都道府県の一覧（`mobile/src/features/household/prefectures.ts`）の表記と同じである。
    2. 検索語を、次の順に試し、合う候補が見つかったところで止める：(i) 市区町村をそのまま（例：「町田市」「札幌市」）、(ii) 末尾の「市・区・町・村」を除いた名前（残りが2文字以上のとき。例：「世田谷区」→「世田谷」。「港区」→「港」は引かない）、(iii) 2文字めより後に「市」がある場合は「市」までの名前（政令指定都市の区。例：「横浜市港北区」→「横浜市」。先頭の「市」では切らない。例：「市川市」）。どの検索語でも、問い合わせに失敗したら「見つからない」ではなくエラーにする。
    3. 合う候補は、`name` が検索語と一致する、または `admin2` が世帯の市区町村（(iii) では市の名前）と一致するもの。`admin2` で一致するものを先にし、同じなら `feature_code` が行政の中心（`PPLA`・`PPLA2`・`PPLA3`・`PPLC`）のもの、次に `population` の多いものを選ぶ。
  - **確かめた例**：「世田谷区」「府中市」「大和市」「軽井沢町」「港北区」は、そのままでは結果がない。「世田谷」は 東京都・admin2「世田谷区」、「府中」は 東京都・admin2「府中市」（ほかに千葉県・茨城県の「府中」）、「伊達市」は北海道だけを返し、「伊達」で福島県・admin2「伊達市」が出る。「軽井沢」は長野県・admin2「北佐久郡」（`name` で一致）。「札幌市」「京都市」「横浜市」「町田市」「那覇市」は、そのままで見つかる。
  - **実際の応答の固定**：確かめた例の応答は、`internal/adapter/openmeteo/testdata/` に、使う項目だけに縮めて置く（地名のデータは GeoNames、CC BY 4.0）。
  - **知られている限界**：同じ都道府県に同じ名前の地名がある場合（例：広島県の「府中町」で、府中市の中の「府中町」が返る）、別の場所を選ぶことがある。0.1度の粗さと「判断はユーザーに委ねる」前提で受け入れ、気づいたら規則を足す。
  - 規則の実装とテストは、確かめた例を固定の応答にして書く。
- **タイムアウト**：1回の問い合わせを10秒で打ち切る。HTTP 429・5xx はジョブの失敗の件数に数え、次の定期実行でやり直す（その場ではやり直さない）。
- **確かめたこと**（2026-12-17）：日ごとの湿度の項目名は `relative_humidity_2m_mean`・`relative_humidity_2m_min` で正しい。複数の地点の応答の形は上の「応答の形」のとおり。利用回数の上限への数え方（地点ごとに1回と数えるか）は、公開の前に料金のページで確かめ直す（Phase 5）。
- **偽物の提供元**（`internal/adapter/fakeweather`、`WEATHER_PROVIDER=fake`）：そろった地域に東京の位置（35.7, 139.7）を返し、どの地点にも日本時間の今日から穏やかな晴れの決まった予報を返す。市区町村が「みつからない市」なら見つからない、「つながらない市」なら問い合わせられない、として扱う（状態の変わり方を E2E で確かめるため）。
- **帰属の表示**（要件3-4）：
  - 天気：「Weather data by Open-Meteo.com」のリンクを、天気を表示する場所の近くに置く（Open-Meteo のライセンスのページが「データを表示する場所の近くにリンクを置く」ことを求める）。
  - 地名のデータ：Open-Meteo の Geocoding のページは、帰属に「Location data based on GeoNames」を挙げ、ライセンスのページは GeoNames のデータを CC BY 4.0 としている。本機能は、地名のデータを座標を引くためだけに使い、利用者に地名のデータを表示しない（表示する地名は利用者の入力で、座標も API で返さない）。CC BY 4.0 の帰属の条件は、素材を共有（表示・配布）するときにかかるため、表示の義務はないと読める。ただし表示の手間は小さいので、アプリの中で確認できる場所（設定のライセンスやクレジットの一覧など）に「Location data based on GeoNames」を載せる。地域の行の近くには置かなくてよい。Phase 5 で公開する前に、商用の条件とあわせて確かめ直す。

#### postgres（`internal/adapter/postgres/weather.go`）
```go
type WeatherRepository interface {
    // Points は、位置がある世帯の、重複のない地点の一覧を返す。
    Points(ctx context.Context) ([]domain.GridPoint, error)
    // Replace は、地点の予報を置き換えて保存し、前の予報（なければゼロ値）と、保存した予報を返す。
    // 保存した予報は DB で丸めた後の値で、助言を作り直すかは previous と saved を比べて決める
    // （丸める前の値と比べると、同じ予報でも毎回「変わった」になるため。タスク 2.1 で決めた）。
    Replace(ctx context.Context, f domain.Forecast) (previous, saved domain.Forecast, err error)
    // Forecast は、地点の予報を返す。なければ false。
    Forecast(ctx context.Context, p domain.GridPoint) (domain.Forecast, bool, error)
    // HouseholdsAt は、その地点にある世帯の ID を返す。
    HouseholdsAt(ctx context.Context, p domain.GridPoint) ([]uuid.UUID, error)
    // NotifyChanged は、地点にある世帯に weather の変更通知を出し、その世帯の ID を返す（タスク 2.4）。
    // 予報の保存（Replace）とは別のトランザクションにする。変わったかの判定（今日がいつか）は app が持つため。
    NotifyChanged(ctx context.Context, p domain.GridPoint) ([]uuid.UUID, error)
    // Prune は、before より前の日の予報と、どの世帯も使っていない地点の予報を消す。
    Prune(ctx context.Context, before civil.Date) (int64, error)
}
```

### ジョブ

#### WeatherFetchJob（`internal/job/weather.go`、名前は `weather-fetch`）
- **きっかけ**：Cloud Scheduler から、1日に4回（日本時間の 4:30・10:30・16:30・22:30）。朝の 4:30 は、日次の助言（`daily-advice`）より前にする。
- **入力**：位置がある世帯の地点の一覧
- **処理**：引き直しを待っている世帯の位置を引く（`ResolvePending`、1回に100世帯まで）→ 地点を50ずつまとめて取得 → 地点ごとに置き換えて保存 → 今日・明日の予報が前と変わった地点の世帯に `weather` の変更通知を出し、植物を `weather_updated` で評価（4.1）→ 今日より前の日の予報と、使われない地点の予報を消す
- **件数**（タスク 2.4）：処理件数は取って保存した地点の数、失敗の件数は取れなかった地点と位置を引けなかった世帯の数。引いた世帯の数・予報が変わった地点の数・消した行の数は、ジョブのログ（`weather fetched`）に出す。
- **冪等性**：保存は地点ごとの置き換えで、提案は重複防止のキーで増えない。二重に起動されても、ジョブのロック（既存の `Locker`）で同時に1つだけ動く。
- **失敗**：地点ごとに失敗を数え、成功した地点は保存する。すべて失敗しても、前の予報が残るので、今日やること一覧と日次の助言は動く（要件9-1）。すべての地点で失敗したら、エラーのレベルでログに出す（ジョブ自体は成功として返し、Cloud Scheduler にその場でやり直させない。次の定期実行で取る）。DB を読めない・書けないときは、ジョブのエラーにする。
- **利用回数の見積もり**：地点の数 × 4回/日。Open-Meteo の無料の枠（1日1万回未満）では、地点が1つずつ数えられるとしても、2,000地点ほどまで収まる。家族で使う段階では十分で、一般公開の前に見直す（判断1）。

#### DailyAdvice（既存、`daily-advice`）
- 変更しない。WeatherAdvisor が `daily` をきっかけに持つので、日が変わったら、保存済みの予報（3日分を持っているので、取得に失敗した日も今日の分がある）で今日の提案を作る。

### API の取り決め（追加）
互換性のルール（MVP の「API の取り決め」）に従い、項目とエンドポイントの追加だけを行う（要件9-5）。

新しいエンドポイントは作らない。世帯の応答（`Household`）と今日やること一覧の応答に項目を加える。

**冬の警告・まとめた助言の追加**（2026-12-22・12-23、要件10・11）：
```typescript
// POST /suggestions/{sid}/dismiss の要求の本文（任意。今は本文なし）
type DismissSuggestionRequest = {
  muteThisSeason?: boolean; // 冬の警告だけ。見送ったメンバーに、その冬の期間が終わるまで、いまの対象の植物を出さない
};
// Suggestion に加える項目
type SuggestionAddition = {
  mutableForSeason: boolean; // 「この冬は再表示しない」を選べる提案か
};
// TodayList に加える項目。規則ごとに世帯に1件で、一覧を読むメンバーが非表示にした植物を除く
type HouseholdAdvice = {
  suggestion: Suggestion;                          // plantId はない
  plants: { plantId: string; plantName: string }[]; // 1件以上
};
type TodayListAddition = { householdAdvice: HouseholdAdvice[] };
// Species に加える項目（出典で確かめた種類だけ true。ほかは項目がない）
type SpeciesAddition = { winterIndoor?: boolean };
// Household に加える項目
type HouseholdAddition = { winterSeason: boolean };
```
- 天気の助言（暑さ・風・寒さ）は、`plantAdvice` から `householdAdvice` に移る。公開の前なので、`plantAdvice` に出ていたことの互換は持たない（アプリのタスク 6.3 を合わせて直す）
世帯の作成・変更（`POST /households`、`PATCH /households/{hid}`）は、地域から位置を引くようになるが、要求の形もエラーも変わらない。

```typescript
// 追加する型（OpenAPI で定義し、openapi-typescript で生成する）
// 天気に使っている世帯の地点。座標は返さない（アプリで使わず、地名のデータから引いた値を外に出さないため）
type HouseholdLocation = {
  label: string;      // 世帯の地域からつくった地名（例：「東京都 世田谷区」）
};

// 世帯の天気の状態。値は今後も追加されうるので、アプリは知らない値のとき状態を出さない
type WeatherStatus = 'active' | 'pending' | 'place_not_found' | 'region_incomplete';

type TodayWeather = {
  label: string;          // 世帯の地域からつくった地名
  date: string;           // YYYY-MM-DD
  weatherCode?: number;   // WMO の天気コード（アプリが文言とアイコンに変える）
  tempMaxC?: number;
  tempMinC?: number;
  precipProbability?: number;
  humidityMean?: number;  // 平均の相対湿度（%、整数）。外の湿度の予報で、室内の湿度ではない（2026-12-17 に追加）
  fetchedAt: string;      // RFC 3339
  stale: boolean;         // 取得から12時間を過ぎている
  provider: string;       // 例："open-meteo"（アプリが帰属の表示を選ぶ）
};

// 既存の型への追加
// Household に weatherStatus: WeatherStatus（必須）と location?: HouseholdLocation（active のときだけ）
// TodayList に weather?: TodayWeather と plantAdvice: PlantAdvice[]
type PlantAdvice = {
  plantId: string;
  plantName: string;
  suggestion: Suggestion; // 既存の提案の型
};
```
- **スキップの理由**：MVP のスキップの理由の `bad_weather`（天気が悪い）を使う（要件7-5）。アプリは、天気の「今日は不要」の助言からスキップするとき、この理由を初期値にする。
- **未実装の間**：API 定義を実装より先に追加する（タスク 1.1）。地域から位置を引く処理ができるまで、`weatherStatus` は、地域がそろっていれば `pending`、そろっていなければ `region_incomplete` を返し、`location` は返さない。
- **変更通知**：`ChangeEntity` に `weather` を加える。世帯ごとのイベントで、アプリは今日やること一覧を取り直す。知らない種類は無視する決まりなので、古いアプリでも壊れない。

### クライアントの構成（アプリ担当が実装する）
- **世帯の地域の行の状態**：世帯の設定の地域の行に、`weatherStatus` に応じた状態を出す（天気に使っている地名・市区町村が見つからない・市区町村が未設定・引き直しを待っている）。天気のための設定の画面や操作は作らない。地域の編集は、MVP どおりオーナーだけ（要件1-11）。
- **帰属**：「Location data based on GeoNames」は、アプリの中で確認できる場所（設定のライセンスやクレジットの一覧など）に載せる（「openmeteo」の項の帰属の表示）。
- **今日やること一覧**：上に今日の天気（天気・最高と最低の気温・降水確率・地名）。`stale` なら取得の時刻を添える。天気の表示の近くに「Weather data by Open-Meteo.com」のリンクを置く（Open-Meteo のライセンスが、データを表示する場所の近くにリンクを求めるため）。
- **助言**：タスクへの助言は、既存の TaskCard の表示（`avoid`・`conditional`）をそのまま使う。`plantAdvice` は、一覧の中に「天気の助言」としてまとめて表示する。
- **位置がないとき**：`weatherStatus` が `region_incomplete` または `place_not_found` の間、適した場所で、地域の市区町村を入れる（直す）と天気の助言を受けられることを控えめに案内する（要件1-8）。閉じられるようにする。
- **文言**：天気コードの文言・助言の文言は i18n のキーから引く（`weather.*`）。

## データモデル

### 物理データモデル（PostgreSQL、マイグレーション `00007_household_weather.sql`（世帯の列、タスク 1.2）と `00008`（予報のテーブル、タスク 2.1））

```sql
-- 世帯の位置と天気の状態（要件1）。位置は地域から引き、active のときだけある
ALTER TABLE households
  ADD COLUMN weather_status      text NOT NULL DEFAULT 'region_incomplete',
  ADD COLUMN weather_lat         numeric(4, 1),
  ADD COLUMN weather_lon         numeric(4, 1),
  ADD COLUMN weather_resolved_at timestamptz,   -- 最後に位置を引いた日時（見つからなかった場合も入れる）
  ADD CONSTRAINT households_weather_status_check CHECK (
    weather_status IN ('active', 'pending', 'place_not_found', 'region_incomplete')
  ),
  ADD CONSTRAINT households_weather_point_check CHECK (
    (weather_lat IS NULL) = (weather_lon IS NULL)
    AND (weather_status = 'active') = (weather_lat IS NOT NULL)
  ),
  ADD CONSTRAINT households_weather_range_check CHECK (
    weather_lat BETWEEN -90 AND 90 AND weather_lon BETWEEN -180 AND 180
  );
CREATE INDEX households_weather_point_idx ON households (weather_lat, weather_lon) WHERE weather_lat IS NOT NULL;
CREATE INDEX households_weather_pending_idx ON households (id) WHERE weather_status = 'pending';

-- すでに地域がそろっている世帯（開発の DB を含む）は、引き直しを待つ状態にし、weather-fetch で位置を引く
UPDATE households SET weather_status = 'pending'
  WHERE coalesce(region_prefecture, '') <> '' AND coalesce(region_city, '') <> '';

-- 地点ごとの日ごとの予報（要件2）。世帯のデータではない（地点は世帯をまたいで共有する）
CREATE TABLE weather_forecasts (
  grid_lat       numeric(4, 1) NOT NULL,
  grid_lon       numeric(4, 1) NOT NULL,
  forecast_date  date NOT NULL,
  provider       text NOT NULL,
  fetched_at     timestamptz NOT NULL,
  weather_code   smallint,
  temp_max_c     numeric(4, 1),
  temp_min_c     numeric(4, 1),
  precipitation_mm numeric(5, 1),
  precip_probability smallint,
  humidity_mean  smallint,
  humidity_min   smallint,
  uv_index_max   numeric(4, 2),
  shortwave_sum_mj numeric(5, 2),
  sunshine_hours numeric(4, 2),
  wind_max_ms    numeric(4, 1),
  gust_max_ms    numeric(4, 1),
  PRIMARY KEY (grid_lat, grid_lon, forecast_date)
);
```
- **numeric(4, 1)** の緯度・経度は、0.1度単位で `-180.0`〜`180.0` を表せる。浮動小数点の誤差で、同じ地点が別のキーにならないように numeric にする。
- **予報の置き換え**：地点の行を1つのトランザクションで、ロックして読み、消して入れ直す。前の予報と、入れ直した行（丸めた後の値）を返し、両者を比べて助言を作り直すかを決める。
- **世帯の条件**：`weather_forecasts` は世帯に属さない共有のデータなので、`household_id` を持たない（植物マスタと同じ扱い）。世帯から読むときは、必ず世帯の位置の地点で絞る。
- **天気の状態を列に持つ理由**：「見つからない」と「引き直しを待っている」は地域だけからは決まらないので、状態を保存する。`region_incomplete` も保存し、状態の出どころを1つにする（地域の保存と同じトランザクションで改める）。
- **提案**：`suggestions` は変えない。天気の助言は `provider_id='weather.v1'`、`valid_from = valid_until = 今日` で保存する。

### 冬の警告とまとめた助言のデータ（2026-12-22 追加・12-23 改訂、マイグレーション `00010`（植物マスタの列、タスク 8.1）と `00011`（まとめた助言と非表示、タスク 8.2））
```sql
-- 植物マスタ：冬は室内で管理する種類か。出典で確かめた種類だけ true。わからなければ NULL（false は CHECK で入れられない）
ALTER TABLE species ADD COLUMN winter_indoor boolean CHECK (winter_indoor IS NOT FALSE);

-- まとめた助言の対象の植物
CREATE TABLE suggestion_targets (
  suggestion_id uuid NOT NULL REFERENCES suggestions (id) ON DELETE CASCADE,
  plant_id      uuid NOT NULL,
  household_id  uuid NOT NULL,
  PRIMARY KEY (suggestion_id, plant_id),
  FOREIGN KEY (plant_id, household_id) REFERENCES plants (id, household_id) ON DELETE CASCADE
);

-- メンバーごとの非表示（見送り・この冬は再表示しない）
CREATE TABLE advice_hides (
  user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  household_id uuid NOT NULL,
  plant_id     uuid NOT NULL,
  group_key    text NOT NULL,   -- 例：winter:winter_indoor
  hidden_until date NOT NULL,   -- この日まで出さない
  PRIMARY KEY (user_id, plant_id, group_key),
  FOREIGN KEY (plant_id, household_id) REFERENCES plants (id, household_id) ON DELETE CASCADE
);
```
- **winter_indoor の値**：植物マスタの出典（みんなの趣味の園芸）の「冬は室内に取り込みます」「冬は室内に置きます」「冬は室内の明るい場所で…冬越し」を根拠に true にする（タスク 8.1 の結果：モンステラ・ポトス・サンセベリア・パキラ・ガジュマル・ベンジャミン・カシワバゴムノキの7種類）。シェフレラ（「東京以西なら冬でも戸外で冬越しする」）は NULL。`species.yaml` の検証の決まり（値を入れた項目は、どれかの出典の `fields` に挙げる）に乗せる
- **false を使わない理由**：今の規則は「true なら出す」だけで、false と NULL を分ける使い道がない。出典にない「室内でなくてよい」を値にしないため
- **household_id を持つ理由**：世帯の条件で読むことを、ほかの世帯のデータの表と同じにするため
- **世帯を抜けたメンバー**：`advice_hides` の行は残るが、世帯のデータとして読まれないので害はない（同じ世帯に戻れば、その冬の非表示が戻る）
- **提案のまとめの鍵**：`suggestions` に `group_key text` を足し、まとめた提案だけに入れる（今日の一覧で `householdAdvice` と `plantAdvice` を分けるため）
- **タスク 8.2 の作り**（2026-12-25）：
  - `suggestions` に CHECK `suggestions_group_has_no_plant`（`group_key` があれば `plant_id`・`task_id` は NULL）を足した。まとめた助言の重複防止のキーは `<group_key>:<今日>`（例：`weather:heat_outdoor:2026-12-25`）で、世帯の一意の索引（`household_id, dedupe_key`）がそのまま「世帯で1日1件」を守る
  - 保存（`SaveGroup`）：入れてみて、あれば行ロックしてから、内容（理由の予報の値など）か状態が変わったときだけ書き換え、撤回済みなら未回答に戻す。対象は、外れた植物を消し、増えた植物を足す。内容・状態・対象のどれかが変わったときだけ変更通知（植物は空）を出す
  - 撤回（`RetractGroups`）：プロバイダの、今日に始まる未回答のまとめた助言のうち、今回作らなかった鍵のものを撤回する
  - 評価（`EvaluateHousehold`）：世帯の植物を1つずつ評価してまとめた提案を集め、終わってからプロバイダごとに保存・撤回する。**植物の評価にプロバイダが1つでも失敗したら（植物が読めなかったときも。消えた植物は除く）、そのプロバイダのまとめた助言は保存も撤回もしない**（一部の植物だけでまとめると、失敗した植物が対象から漏れるため）。保存に失敗したまとめた助言は撤回しない。1つの植物の評価（植物の登録・タスクの変更など）では、ほかの植物があてはまるかわからないので、まとめた提案は記録だけして保存しない（置き場所の変化では、タスク 8.6 で世帯をまとめて作り直す）
  - **日次の助言のジョブ**は、植物ごとから**世帯ごと**の評価に変えた（`AdviceHouseholdIDs`：アーカイブしていない植物を持つ世帯）。結果の処理数は世帯の数になる
  - 非表示（`Hide`）：行ロックし、未回答・期限内かを確かめてから、いまの対象の植物を `advice_hides` に入れる（あれば遅いほうの日）。提案の状態は変えない。変更通知（更新）を出す
  - 採用はできない（409 `not_acceptable`）。1人の採用で世帯の状態を変えないため

## エラー処理

### 方針
| 場面 | 扱い |
|---|---|
| 地域から位置が見つからない | 世帯の保存は成功のまま。`weatherStatus = place_not_found` |
| 位置を引くときに提供元に問い合わせられない | 世帯の保存は成功のまま。`weatherStatus = pending` にし、`weather-fetch` で引き直す |
| 位置が決まった直後の予報の取得の失敗 | 世帯の保存は成功のまま。ログに残し、次の定期実行で取得する |
| 定期の取得の失敗 | 地点ごとに数えてログに出す。前の予報を残す |
| プロバイダのエラー・panic | 既存の SuggestionService の扱い（そのプロバイダだけ飛ばす） |
| 規則のしきい値・出典がない | その規則の助言を出さない（エラーにしない） |

### 監視
- `weather-fetch` は、既存のジョブの仕組みで、処理件数（取得した地点）・失敗の件数・所要時間をログに出す。
- すべての地点で失敗した実行は `error` のレベルでログに出す（提供元の障害や、利用回数の上限に気づくため）。

## テスト戦略

### 単体テスト（Go）
- `NewGridPoint`：0.1度への丸め（境目の値、負の値）、範囲の外
- `Region.Complete`・`Region.Label`：都道府県だけ・市区町村だけ・未設定
- `Forecast.SameFrom`：今日・明日の値が変わったか、日がずれた予報との比べ方
- `WeatherAdvisor`：規則ごとに、出す・出さない（屋外と室内、置き場所の未設定、種類の性質、しきい値が nil、予報の項目が nil、南半球の向き）。しきい値は仮の値を入れた `WeatherRules` で渡す
- `WeatherRules.Validate`：出典のない値、`DefaultWeatherRules` に出典がそろっていること
- `openmeteo`：`httptest.Server` で、複数の地点の応答の読み取り、単位の変換（秒 → 時間）、項目の欠け、429・5xx・タイムアウト。`ResolvePlace` の合わせ方の規則を、確かめた例（世田谷区・府中市・伊達市・軽井沢町・横浜市港北区・見つからない名前）の固定の応答で確かめる

### 結合テスト（Go + testcontainers の PostgreSQL）
- 地域の設定 → 位置の引き当て → 予報の取得 → 提案の保存 → 今日やること一覧に天気とタスクへの助言が出る
- 予報が変わったとき、返されなくなった今日の提案が撤回され、変更通知が出る
- 見送った助言が、その日の再評価で再び作られず、翌日の日付では作られる
- 地域の市区町村を消すと、天気の助言が撤回され、今日の一覧から天気が消え、状態が `region_incomplete` になる
- 提供元に問い合わせられないとき、地域の保存は成功し `pending` になり、`weather-fetch` で `active` になる。見つからない市区町村は `place_not_found` になる
- 引き当ての間に地域がまた変わったとき、古い結果で上書きしない
- 近い2つの世帯が同じ地点になり、取得が1回で済む。使われない地点の予報が消える

### クライアントのテスト（アプリ担当）
- 天気の表示（古い予報の表示・予報がないとき）、`plantAdvice` の表示、地域の行の天気の状態の表示（知らない値のときは出さない）

### 性能
- 今日やること一覧に天気と `plantAdvice` を加えたあとも、タスク 20.3 の性能のテスト（`make test-perf`）で目標（p95 300ms）を満たすことを確かめる
- **結果**（タスク 5.2、2026-12-20）：植物200株・タスク600件の世帯に、地点と7日分の予報（ほかの地点を含めて約3,500行）、屋外の100株の2年分の天気の助言（約7万3千件。未回答は今日の分だけ）を加えて測った
  - 初めは p95 が約42ms（天気なしは約6〜8ms）で、目標は満たしたが、提案の表を丸ごと順に読んでいた。提案の表はすべての世帯の過去の助言で伸び続けるので、利用者と年数に比例して遅くなる
  - 未回答の提案だけの部分インデックス `suggestions_pending_idx (household_id, valid_from) WHERE status = 'pending'`（マイグレーション 00009）を足し、p95 は約8ms に戻った。今日やること一覧・提案の一覧・撤回の問い合わせが、このインデックスを使う
- **結果**（タスク 8.2、2026-12-25）：暑さの助言を、世帯で1日1件のまとめた助言（2年分、対象は屋外の100株ずつ、約7万3千行の対象）と、メンバーの切れた非表示（100行）に置き換えて測った。今日やること一覧の p95 は約8ms（7.9ms）で変わらない

## セキュリティ
- **位置の扱い**：アプリは端末の位置情報を読まない。保存するのは、地域から引いて丸めた位置だけである（要件1-3）。
- **公開の範囲**：世帯の天気の状態と地名は、世帯の取得（`GET /households`）でメンバーにだけ返す（要件9-4）。座標は API で返さない。予報のテーブルは世帯を含まないので、ほかの世帯の位置は漏れない。
- **外部への送信**：Open-Meteo に送るのは、丸めた地点と、世帯の地域の市区町村の名前（検索語）だけで、ユーザーや世帯を特定する情報は送らない。
