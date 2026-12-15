# 技術設計書

## 概要
**目的**：世帯の位置の天気予報、植物の種類の性質（植物マスタ）、置き場所の環境を組み合わせて、今日やること一覧に「今日は水やり不要」「窓際から離して」「もし〜なら〜する」といった助言を添える。あわせて、今日の天気を一覧に表示する。

**利用者**：世帯のオーナーが世帯の位置を設定する。メンバー全員が、今日やること一覧で天気と助言を見て、完了・スキップ・見送りを判断する。

**位置づけ**：MVP（`household-plant-care-mvp`）の**拡張**である。MVP の設計の判断3（助言プロバイダと提案テーブル）、日次の助言のジョブ（`AdvisorDailyJob`）、変更の通知（判断1）は、フェーズ2のために先に用意したものであり、本設計はそれらに乗せる。新しく加えるのは、世帯の位置、天気の提供元のアダプター、予報の保存、天気の取得のジョブ、天気の助言のプロバイダである。

### ゴール
- 世帯の位置（市区町村ほどの粗さ）を、オーナーが地名の検索または現在地から設定できる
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
| `advisor.Advisor` とレジストリ | 天気の助言のプロバイダ `WeatherAdvisor`（`weather.v1`）を登録する |
| `advisor.Subject` | その世帯の今日・明日の予報（`Forecast`）を加える |
| `SuggestionService.Evaluate` | 撤回の範囲を広げる。日次・天気の更新のきっかけでは、そのプロバイダの、その植物への「今日の」未回答の提案のうち、今回返さなかったものを撤回する |
| `suggestions` テーブルと `dedupe_key` | キーに日付を入れて、「見送ったらその日は再び出さない」「翌日は作り直す」を、既存の重複防止のまま実現する |
| `DailyAdvice` ジョブ（`daily-advice`） | 天気のプロバイダが `daily` をきっかけに持つので、日が変わったら保存済みの予報で作り直す（天気の提供元が使えない日も動く） |
| ジョブの仕組み（`job.Runner`、`/internal/jobs/{name}`） | 天気の取得のジョブ `weather-fetch` を加える |
| 変更の通知（`pg_notify` → WebSocket） | 提案の変更は既存の `suggestion` のイベントで届く。予報の更新には、世帯ごとの `weather` のイベントを加える |
| 今日やること一覧（`GET /households/{hid}/today`） | 項目を追加する：今日の天気（`weather`）と、タスクに結びつかない助言（`plantAdvice`） |

### 全体構成

```mermaid
graph TB
    subgraph Client[uchinokusa アプリ]
        Settings[世帯の位置の設定画面]
        Today[今日やること一覧 天気と助言]
    end

    subgraph API[uchinokusa API]
        HH[HouseholdLocationService]
        Places[PlaceSearch]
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

    Settings -->|PUT location| HH
    Settings -->|GET places| Places
    Places --> WP
    HH --> DB
    HH -->|位置の設定の直後に取得| WJob
    SCH --> WJob
    SCH --> DJob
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
- **外部のサービスはジョブからだけ呼ぶ**：今日やること一覧は、保存済みの予報と提案を読むだけにする（要件9-2）。例外は、位置を設定した直後の1回の取得（要件2-2）と、地名の検索である。
- **提供元はアダプターに閉じ込める**：アプリもドメインも Open-Meteo を知らない。地名の検索もサーバーを経由させ、提供元を差し替えてもアプリを変えずに済むようにする（要件2-8）。

### 技術の整合
- 新しいライブラリは使わない。Open-Meteo の呼び出しは標準の `net/http` と `encoding/json` で書く（キーが要らず、手書きでも小さい）。
- アプリは、現在地のために `expo-location` を加える（端末の位置の取得と、OS による座標から地名への変換）。アプリ担当の判断で加える。
- テストは、Open-Meteo を `httptest.Server` で置き換える。結合テストは既存の testcontainers の PostgreSQL を使う。

### 重要な設計判断

#### 判断1：天気の提供元は Open-Meteo とし、`WeatherProvider` のインターフェースの後ろに置く
- **背景**：無料で、助言に要る項目（降水量・降水確率・湿度・日差し・風）がそろい、地名の検索もある提供元が要る。一方で、Open-Meteo の無料の枠は商用でない使い方に限られ、海外に広げるときには Google の Weather API なども候補になる（要件の「対象外」）。
- **代替案**：MET Norway（商用でも無料だが、人による規約の同意と連絡先つきの User-Agent が要り、地名の検索がない）、OpenWeatherMap（カードの登録が要る）、Apple WeatherKit（Apple Developer Program が前提）、気象庁の JSON（正式な API ではない）。比べた結果は `docs/decisions/0039` に残す。
- **採用**：Open-Meteo の Forecast API と Geocoding API を使う。`app.WeatherProvider`（予報の取得と地名の検索）のインターフェースを定め、`internal/adapter/openmeteo` が実装する。保存する予報は、提供元によらない `domain.WeatherDay` の形にし、提供元の名前は記録だけする。
- **理由**：キーも登録も要らず、ローカルの開発とテストがすぐ始められる。差し替えはアダプターの追加と、`main.go` での組み替えで済む。
- **トレードオフ**：提供元によって取れる項目が違う（例：降水確率がない）。`domain.WeatherDay` の項目は「なければ nil」とし、項目がない助言は出さない。
- **公開の前の確認**：Open-Meteo は「個人または非営利の、サブスクリプションも広告もないアプリ」を商用でない使い方の例に挙げている。Phase 5 で公開する前に、利用条件を確かめ直す（必要なら問い合わせる）。日本の予報には気象庁のモデルが使われるため、気象庁の利用規約もあわせて確かめる。

#### 判断2：世帯の位置は 0.1度（約10km）に丸めて保存し、予報は丸めた地点ごとに持つ
- **背景**：天気には市区町村ほどの位置で足り、正確な位置は保存したくない（要件1-3）。また、近くの世帯の取得をまとめたい（要件2-5）。
- **代替案**：(a) 正確な座標を保存する、(b) 都道府県・市区町村の文字列から座標を引く（MVP の地域の項目を使う）、(c) 0.01度（約1km）に丸める
- **採用**：サーバーで緯度・経度を 0.1度単位に丸めて保存する（アプリが送った値を信用しない）。予報は丸めた地点（`grid_lat`、`grid_lon`）をキーに保存し、世帯は自分の地点の予報を読む。
- **理由**：0.1度は緯度でおよそ11km、日本の経度でおよそ9kmで、市区町村ほどの粗さにあたる。日本の予報のモデル（気象庁 MSM、約5km）と比べても、助言の判断（雨か・寒いか）に影響しない。丸めた値は、自宅の位置を特定できない。0.01度（約1km）では、町名ほどまで絞れてしまう。
- **トレードオフ**：山と平地の境目などで、実際の天気とずれることがある。助言は判断材料であり、ユーザーが最終的に決める前提なので受け入れる。
- **MVP の地域（都道府県・市区町村）との関係**：地域の文字列はそのまま残し、位置とは別の項目にする。位置の表示用の地名は、位置の項目が持つ。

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

### 世帯の位置の設定
```mermaid
sequenceDiagram
    participant App as アプリ オーナー
    participant API as uchinokusa API
    participant P as WeatherProvider
    participant DB as PostgreSQL

    App->>API: GET /v1/places?q=世田谷
    API->>P: SearchPlaces
    P-->>API: 候補 名前 都道府県 緯度経度
    API-->>App: 候補の一覧
    Note over App: 現在地を使う場合は 端末で座標と地名を得る
    App->>API: PUT /v1/households/{hid}/location
    API->>API: オーナーか確かめ 0.1度に丸める
    API->>DB: 世帯の位置を保存 household の変更通知
    API->>P: その地点の予報を取得 タイムアウト5秒
    alt 取得できた
        API->>DB: 予報を保存 weather の変更通知
        API->>API: 世帯の植物を weather_updated で評価
    else 失敗
        Note over API: 位置の保存は成功のまま 次の定期実行で取得
    end
    API-->>App: 200 世帯
```

### 天気の取得と助言の作り直し（WeatherFetchJob）
```mermaid
flowchart TD
    A[Cloud Scheduler から weather-fetch] --> B[位置が設定された世帯の 地点の一覧を読む]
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
| 1.1 | 地名から地点を選ぶ | PlaceSearch、openmeteo アダプター | `GET /v1/places` |
| 1.2、1.4 | 現在地は設定のときだけ | アプリ（`expo-location`） | — |
| 1.3 | 丸めて保存 | `domain.NewHouseholdLocation` | `PUT /households/{hid}/location` |
| 1.5 | 変更・解除の反映 | HouseholdLocationService、SuggestionService | `PUT` / `DELETE /households/{hid}/location`、変更通知 |
| 1.6 | 世帯ごとの位置 | `households` の列 | — |
| 1.7、1.8 | 未設定なら天気なし・控えめな案内 | WeatherAdvisor、TodayQuery、アプリ | `weather` がない今日の一覧 |
| 1.9、1.10 | 全員が見られ、変えられるのはオーナーだけ | Authorizer（`ActionHouseholdManage`） | `Household.location` |
| 2.1、2.4、2.6 | 定期取得・失敗時は前の予報・取得日時 | WeatherFetchJob、WeatherRepository | `POST /internal/jobs/weather-fetch` |
| 2.2 | 設定の直後に取得 | HouseholdLocationService | — |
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
| 9.3、9.4 | 権限の検証・位置を公開しない | Authorizer | — |
| 9.5 | 項目の追加だけ | `api/openapi.yaml` | — |
| 9.6 | 日本語・i18n のキー | WeatherAdvisor（`messageKey`）、アプリ | — |

## コンポーネントとインターフェース

### サーバーの構成（追加と変更）
```
server/internal/
├── domain/
│   ├── household_location.go   世帯の位置の値（丸め・検証）           … 追加
│   └── weather.go              日ごとの予報、地点、予報が変わったかの判定 … 追加
├── app/
│   ├── household_location.go   位置の設定・解除、地名の検索            … 追加
│   ├── weather.go              WeatherProvider のインターフェース       … 追加
│   ├── suggestion.go           撤回の範囲を広げる                      … 変更
│   └── today.go                天気と、タスクに結びつかない助言を加える … 変更
├── advisor/
│   ├── advisor.go              Subject に予報、きっかけ weather_updated … 変更
│   ├── weather.go              WeatherAdvisor（weather.v1）            … 追加
│   └── weather_rules.go        園芸の値と出典（WeatherRules）           … 追加
├── adapter/
│   ├── openmeteo/              Forecast API・Geocoding API の呼び出し   … 追加
│   ├── postgres/weather.go     予報の保存・読み出し                    … 追加
│   └── httpapi/                位置・地名の検索・今日の一覧の項目        … 変更
└── job/weather.go              WeatherFetchJob（weather-fetch）       … 追加
```

### ドメイン

#### HouseholdLocation（`internal/domain`）
- **責務**：世帯の位置の値を検証し、丸める。

```go
// GridPoint は、0.1度に丸めた地点である。予報を保存するキーにもなる。
type GridPoint struct {
    Lat float64 // -90.0〜90.0、0.1刻み
    Lon float64 // -180.0〜180.0、0.1刻み
}

// HouseholdLocation は、世帯の位置である（要件1-3）。
type HouseholdLocation struct {
    Point GridPoint
    Label string    // 表示用の地名（例：「東京都 世田谷区」）。1〜50文字
    SetAt time.Time
}

// NewHouseholdLocationInput は、アプリが送った緯度・経度を検証して丸める。範囲の外・地名が空なら ValidationError。
func NewHouseholdLocationInput(lat, lon float64, label string) (HouseholdLocation, error)
```
- **不変条件**：保存する緯度・経度は、常に0.1度単位である。丸めはサーバーで行う。
- `Household` に `Location *HouseholdLocation` を加える（未設定なら nil）。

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
    // SearchPlaces は、地名から地点の候補を返す。
    SearchPlaces(ctx context.Context, query string, limit int) ([]domain.PlaceCandidate, error)
}

// PlaceCandidate は、地名の検索の候補である。
type PlaceCandidate struct {
    Name   string  // 例：「世田谷区」
    Admin1 string  // 都道府県（例：「東京都」）
    Lat    float64 // 提供元の座標（丸める前）
    Lon    float64
}
```

#### HouseholdLocationService（`internal/app`）
- **責務**：世帯の位置の設定・解除と、地名の検索。
- **権限**：設定・解除はオーナーだけ（`ActionHouseholdManage`。MVP の世帯名の変更と同じ）。地名の検索は、サインインしているユーザーなら誰でも使える（世帯のデータを読まないため）。

```go
type HouseholdLocationService interface {
    // Set は、位置を丸めて保存し、household の変更通知を出す。そのあと、その地点の予報を取りに行き（タイムアウト5秒）、
    // 取れたら保存して、世帯の植物を weather_updated で評価する。取得の失敗は、Set の失敗にしない（要件2-2・2-4）。
    Set(ctx context.Context, userID, householdID uuid.UUID, in domain.HouseholdLocation) (domain.Household, error)
    // Clear は、位置を消し、世帯の天気の助言の未回答のものを撤回する（要件1-5）。
    Clear(ctx context.Context, userID, householdID uuid.UUID) (domain.Household, error)
    // SearchPlaces は、地名から候補を返す。2文字未満なら空を返す（提供元の仕様に合わせる）。
    SearchPlaces(ctx context.Context, userID uuid.UUID, query string) ([]domain.PlaceCandidate, error)
}
```
- 位置の変更（別の地点への付け替え）では、評価で今日の提案を作り直し、新しい地点で返されなかった提案を撤回する（判断3）。

#### SuggestionService の変更（`internal/app/suggestion.go`）
- **撤回の範囲**：きっかけが `daily` または `weather_updated` のとき、プロバイダの、その植物への、有効期間が今日に始まる未回答の提案のうち、キーが今回返したものにないものを撤回する。きっかけが `task_due_changed` のときは、今までどおりタスクの範囲で撤回する。
- **新しい問い合わせ**：`SuggestionRepository.RetractForPlant(ctx, householdID, providerID, plantID, validFrom, keep)`、`RetractProvider(ctx, householdID, providerID)`（位置の解除で使う）。
- 撤回した提案には、既存どおり `suggestion` の `updated` の変更通知を出す。

#### TodayQuery の変更（`internal/app/today.go`）
- 今日やること一覧に、次の2つを加える。どちらも保存済みのデータを読むだけで、天気の提供元は呼ばない（要件9-2）。
  - `Weather`：世帯の位置の地名、地点の予報のうち今日の分、取得した日時、古いかどうか（取得から12時間を過ぎたら古いとする）。位置がない、または今日の予報がなければ nil（要件3-3）。
  - `PlantAdvice`：タスクに結びつかない、今日有効な提案（植物名つき）。いまは天気の助言だけがこれにあたる（要件7-4）。
- 古いとみなす12時間は、園芸の値ではなく表示の決まりなので、コードの定数にする（取得は1日に4回なので、2回続けて失敗したら古いと出る）。

### 助言

#### WeatherAdvisor（`internal/advisor/weather.go`）
- **ID**：`weather.v1`
- **きっかけ**：`daily`、`weather_updated`（新設）
- **入力**：`Context.Subject` の世帯の位置、`Forecast`（今日・明日）、植物マスタ、置き場所、タスク
- **出力**：規則ごとに0か1件の提案。有効期間は今日だけ。理由のパラメーターに、もとにした予報の値と、しきい値を入れる（要件8-4）。

| 規則のID | 対象 | 条件（しきい値は WeatherRules） | 種類・行動 | 対象のタスク |
|---|---|---|---|---|
| `rain_skip_watering` | 屋外 | 今日に水やりのタスクがあり、降水量 ≥ 雨の量のしきい値 | avoid・skip_today | 水やり |
| `rain_maybe` | 屋外 | 今日に水やりのタスクがあり、降水量はしきい値未満で、降水確率 ≥ 降水確率のしきい値 | conditional（もし雨が降らなかったら） | 水やり |
| `humidity_check_soil` | 室内 | 今日に水やりのタスクがあり、平均の湿度が高い・低いのしきい値を外れる | conditional（土の乾き具合を確かめてから） | 水やり |
| `sun_window` | 室内 | 窓際（`near`）・日差しを受けやすい向き・遮光なしで、日差しの強さ ≥ しきい値、かつ種類の好む光が `high` でない | do・info（窓際から離す／レースカーテン越しに） | なし |
| `sun_window_unknown` | 室内 | 窓の向き・距離・遮光のどれかが未入力で、日差しの強さ ≥ しきい値 | conditional（直射日光が当たる場所なら） | なし |
| `sun_outdoor` | 屋外 | 種類の好む光が `low`、日差しの強さ ≥ しきい値 | do・info（日陰に移す） | なし |
| `cold_outdoor` | 屋外 | 今日・明日の最低気温 ≤ 種類の最低温度 ＋ 余裕のしきい値 | do・info（室内に取り込む） | なし |
| `cold_window` | 室内 | 窓際で、今日・明日の最低気温 ≤ 窓際の冷え込みのしきい値 | conditional（夜は窓際から離す） | なし |
| `heat_outdoor` | 屋外 | 最高気温 ≥ 暑さのしきい値 | do・info（日陰に移す・水切れに注意） | なし |
| `wind_outdoor` | 屋外 | 最大の瞬間風速 ≥ 風のしきい値 | do・info（風の当たらない場所へ） | なし |

- **出さない場合**：置き場所が未設定（要件4-5）、規則のしきい値または出典がない（要件8-2）、予報に必要な項目がない（判断1のトレードオフ）、種類の耐寒性がない（`cold_outdoor`、要件6-5）。
- **外の雨と室内**：室内の植物には、外の降水を理由にした `avoid` を作らない（要件4-4）。
- **水やりの傾向**（要件4-6）：`humidity_check_soil` の湿度の上下のしきい値を、植物マスタの水やりの傾向（`less`／`moderate`／`more`）ごとに持てるようにする。値と出典がなければ、傾向によらない値を使う。
- **日差しを受けやすい向き**：南・南東・南西・西（北半球）。南半球では北・北東・北西・西にする（MVP の `Hemisphere` を使う）。この向きの決め方も、WeatherRules に出典とともに持つ。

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
    ColdMarginC         *Threshold // 種類の最低温度に近づいたとみなす余裕
    WindowColdC         *Threshold // 窓際が冷え込むとする外の最低気温
    HeatC               *Threshold // 屋外で暑さに注意する最高気温
    WindGustMS          *Threshold // 屋外で風に注意する瞬間風速
}

// DefaultWeatherRules は、出典を調べて決めた値である。値ごとに出典を docs/decisions に残す。
var DefaultWeatherRules WeatherRules

// Validate は、出典のない値・単位の誤りを見つける。起動時とテストで確かめる。
func (r WeatherRules) Validate() error
```
- **値の決め方**：値はタスク「園芸の値の出典を調べる」で決め、判断の記録（`docs/decisions`）に出典と読み取り方を残す。AI の知識では決めない。出典が見つからない規則は nil のままにし、その規則の助言は出さない。
- **テスト**：テストでは、仮の値を入れた `WeatherRules` を渡して規則の動きを確かめる。本番の値（`DefaultWeatherRules`）のテストは、出典があること（`Validate`）だけを確かめる。

### アダプター

#### openmeteo（`internal/adapter/openmeteo`）
- **Forecast**：`GET https://api.open-meteo.com/v1/forecast`
  - `latitude`・`longitude` はカンマ区切りで、複数の地点をまとめる（1回あたり最大50地点）
  - `daily`：`weather_code`、`temperature_2m_max`、`temperature_2m_min`、`precipitation_sum`、`precipitation_probability_max`、`relative_humidity_2m_mean`、`relative_humidity_2m_min`、`uv_index_max`、`shortwave_radiation_sum`、`sunshine_duration`、`wind_speed_10m_max`、`wind_gusts_10m_max`
  - `timezone`：世帯のタイムゾーン（地点ごと。いまは `Asia/Tokyo`）
  - `forecast_days=3`、`wind_speed_unit=ms`
  - `sunshine_duration`（秒）は時間に直す
- **Geocoding**：`GET https://geocoding-api.open-meteo.com/v1/search?name=&count=10&language=ja`
  - 返す項目のうち `name`、`admin1`、`latitude`、`longitude` を使う
- **タイムアウト**：1回の問い合わせを10秒で打ち切る。HTTP 429・5xx はジョブの失敗の件数に数え、次の定期実行でやり直す（その場ではやり直さない）。
- **実装のときに確かめること**：
  - 日ごとの湿度の項目名（`relative_humidity_2m_mean` など）
  - 複数の地点の応答の形（地点ごとの配列）と、利用回数の上限への数え方
  - 日本語の地名（例：「世田谷」）で検索できるか
- **帰属の表示**：天気は「Weather data by Open-Meteo.com」（CC BY 4.0）、地名の検索は「Location data based on GeoNames」。表示はアプリが行う（要件3-4）。

#### postgres（`internal/adapter/postgres/weather.go`）
```go
type WeatherRepository interface {
    // Points は、位置が設定された世帯の、重複のない地点の一覧を返す。
    Points(ctx context.Context) ([]domain.GridPoint, error)
    // Replace は、地点の予報を置き換えて保存し、前の予報を返す（なければゼロ値）。
    Replace(ctx context.Context, f domain.Forecast) (previous domain.Forecast, err error)
    // Forecast は、地点の予報を返す。なければ false。
    Forecast(ctx context.Context, p domain.GridPoint) (domain.Forecast, bool, error)
    // HouseholdsAt は、その地点にある世帯の ID を返す。
    HouseholdsAt(ctx context.Context, p domain.GridPoint) ([]uuid.UUID, error)
    // Prune は、before より前の日の予報と、どの世帯も使っていない地点の予報を消す。
    Prune(ctx context.Context, before civil.Date) (int64, error)
}
```

### ジョブ

#### WeatherFetchJob（`internal/job/weather.go`、名前は `weather-fetch`）
- **きっかけ**：Cloud Scheduler から、1日に4回（日本時間の 4:30・10:30・16:30・22:30）。朝の 4:30 は、日次の助言（`daily-advice`）より前にする。
- **入力**：位置が設定された世帯の地点の一覧
- **処理**：地点を50ずつまとめて取得 → 地点ごとに置き換えて保存 → 今日・明日の予報が前と変わった地点の世帯に `weather` の変更通知を出し、植物を `weather_updated` で評価 → 古い予報を消す
- **冪等性**：保存は地点ごとの置き換えで、提案は重複防止のキーで増えない。二重に起動されても、ジョブのロック（既存の `Locker`）で同時に1つだけ動く。
- **失敗**：地点ごとに失敗を数え、成功した地点は保存する。すべて失敗しても、前の予報が残るので、今日やること一覧と日次の助言は動く（要件9-1）。
- **利用回数の見積もり**：地点の数 × 4回/日。Open-Meteo の無料の枠（1日1万回未満）では、地点が1つずつ数えられるとしても、2,000地点ほどまで収まる。家族で使う段階では十分で、一般公開の前に見直す（判断1）。

#### DailyAdvice（既存、`daily-advice`）
- 変更しない。WeatherAdvisor が `daily` をきっかけに持つので、日が変わったら、保存済みの予報（3日分を持っているので、取得に失敗した日も今日の分がある）で今日の提案を作る。

### API の取り決め（追加）
互換性のルール（MVP の「API の取り決め」）に従い、項目とエンドポイントの追加だけを行う（要件9-5）。

| メソッド | パス | 概要 | 主なエラー |
|---|---|---|---|
| PUT | `/households/{hid}/location` | 世帯の位置の設定・変更（オーナー） | 403、404、422 |
| DELETE | `/households/{hid}/location` | 世帯の位置の解除（オーナー） | 403、404 |
| GET | `/places?q=` | 地名の検索（サインインしていれば誰でも） | 422、502 weather_unavailable |

```typescript
// 追加する型（OpenAPI で定義し、openapi-typescript で生成する）
type HouseholdLocation = {
  latitude: number;   // 0.1度に丸めた値
  longitude: number;
  label: string;      // 表示用の地名
};

type SetHouseholdLocationRequest = {
  latitude: number;   // 丸める前でよい（サーバーが丸める）
  longitude: number;
  label: string;      // 1〜50文字
};

// GET /places の応答。provider に応じて、アプリが地名のデータの帰属（Open-Meteo なら GeoNames）を表示する
type PlaceSearchResult = {
  places: PlaceCandidate[];
  provider: string;
};

type PlaceCandidate = {
  name: string;
  admin1?: string;
  latitude: number;
  longitude: number;
};

type TodayWeather = {
  label: string;          // 世帯の位置の地名
  date: string;           // YYYY-MM-DD
  weatherCode?: number;   // WMO の天気コード（アプリが文言とアイコンに変える）
  tempMaxC?: number;
  tempMinC?: number;
  precipProbability?: number;
  fetchedAt: string;      // RFC 3339
  stale: boolean;         // 取得から12時間を過ぎている
  provider: string;       // 例："open-meteo"（アプリが帰属の表示を選ぶ）
};

// 既存の型への追加
// Household に location?: HouseholdLocation
// TodayList に weather?: TodayWeather と plantAdvice: PlantAdvice[]
type PlantAdvice = {
  plantId: string;
  plantName: string;
  suggestion: Suggestion; // 既存の提案の型
};
```
- **スキップの理由**：MVP のスキップの理由の `bad_weather`（天気が悪い）を使う（要件7-5）。アプリは、天気の「今日は不要」の助言からスキップするとき、この理由を初期値にする。
- **未実装の間**：API 定義を実装より先に追加する（タスク 1.1）。実装ができるまで、新しいエンドポイントは 501 `not_implemented` を返す。
- **変更通知**：`ChangeEntity` に `weather` を加える。世帯ごとのイベントで、アプリは今日やること一覧を取り直す。知らない種類は無視する決まりなので、古いアプリでも壊れない。

### クライアントの構成（アプリ担当が実装する）
- **世帯の位置の設定画面**：世帯の設定の中に置く。オーナーにだけ編集の操作を出す（要件1-10）。地名の検索（2文字以上で検索）と「現在地を使う」。現在地は、そのときだけ許可を求め、OS の機能で座標から地名を作って `label` にする（提供元に座標から地名を引く API がないため）。地名の検索の結果の近くに GeoNames の帰属を表示する。
- **今日やること一覧**：上に今日の天気（天気・最高と最低の気温・降水確率・地名）。`stale` なら取得の時刻を添える。天気の表示の近くに「Weather data by Open-Meteo.com」のリンクを置く（Open-Meteo のライセンスが、データを表示する場所の近くにリンクを求めるため）。
- **助言**：タスクへの助言は、既存の TaskCard の表示（`avoid`・`conditional`）をそのまま使う。`plantAdvice` は、一覧の中に「天気の助言」としてまとめて表示する。
- **位置が未設定のとき**：一覧に、位置を設定すると天気の助言を受けられることを控えめに案内する（要件1-8）。閉じられるようにする。
- **文言**：天気コードの文言・助言の文言は i18n のキーから引く（`weather.*`）。

## データモデル

### 物理データモデル（PostgreSQL、マイグレーション `00007_weather.sql`）

```sql
-- 世帯の位置（要件1）。どれも NULL なら未設定。3つはそろって設定・解除する
ALTER TABLE households
  ADD COLUMN location_lat     numeric(4, 1),
  ADD COLUMN location_lon     numeric(4, 1),
  ADD COLUMN location_label   text,
  ADD COLUMN location_set_at  timestamptz,
  ADD CONSTRAINT households_location_all_or_none CHECK (
    (location_lat IS NULL) = (location_lon IS NULL)
    AND (location_lat IS NULL) = (location_label IS NULL)
  ),
  ADD CONSTRAINT households_location_range CHECK (
    location_lat BETWEEN -90 AND 90 AND location_lon BETWEEN -180 AND 180
  );
CREATE INDEX households_location_idx ON households (location_lat, location_lon) WHERE location_lat IS NOT NULL;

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
- **予報の置き換え**：地点の行を1つのトランザクションで消して入れ直す。前の予報は、消す前に読んで比べる（助言を作り直すかの判定）。
- **世帯の条件**：`weather_forecasts` は世帯に属さない共有のデータなので、`household_id` を持たない（植物マスタと同じ扱い）。世帯から読むときは、必ず世帯の位置の地点で絞る。
- **提案**：`suggestions` は変えない。天気の助言は `provider_id='weather.v1'`、`valid_from = valid_until = 今日` で保存する。

## エラー処理

### 方針
| 場面 | 扱い |
|---|---|
| 位置の入力の誤り（範囲の外・地名が空や長すぎる） | 422 `validation_failed`、`fields.latitude = invalid` など（MVP の検証エラーと同じ形） |
| オーナー以外の位置の変更 | 403（MVP の権限エラー） |
| 地名の検索で提供元が使えない | 502 `weather_unavailable`。アプリは「いまは検索できません。現在地を使うか、時間をおいてください」を出す |
| 位置の設定の直後の取得の失敗 | 設定は成功のまま。ログに残し、次の定期実行で取得する |
| 定期の取得の失敗 | 地点ごとに数えてログに出す。前の予報を残す |
| プロバイダのエラー・panic | 既存の SuggestionService の扱い（そのプロバイダだけ飛ばす） |
| 規則のしきい値・出典がない | その規則の助言を出さない（エラーにしない） |

### 監視
- `weather-fetch` は、既存のジョブの仕組みで、処理件数（取得した地点）・失敗の件数・所要時間をログに出す。
- すべての地点で失敗した実行は `error` のレベルでログに出す（提供元の障害や、利用回数の上限に気づくため）。

## テスト戦略

### 単体テスト（Go）
- `NewHouseholdLocationInput`：0.1度への丸め（境目の値、負の値）、範囲の外、地名の長さ
- `Forecast.SameFrom`：今日・明日の値が変わったか、日がずれた予報との比べ方
- `WeatherAdvisor`：規則ごとに、出す・出さない（屋外と室内、置き場所の未設定、種類の性質、しきい値が nil、予報の項目が nil、南半球の向き）。しきい値は仮の値を入れた `WeatherRules` で渡す
- `WeatherRules.Validate`：出典のない値、`DefaultWeatherRules` に出典がそろっていること
- `openmeteo`：`httptest.Server` で、複数の地点の応答の読み取り、単位の変換（秒 → 時間）、項目の欠け、429・5xx・タイムアウト

### 結合テスト（Go + testcontainers の PostgreSQL）
- 位置の設定 → 予報の取得 → 提案の保存 → 今日やること一覧に天気とタスクへの助言が出る
- 予報が変わったとき、返されなくなった今日の提案が撤回され、変更通知が出る
- 見送った助言が、その日の再評価で再び作られず、翌日の日付では作られる
- 位置の解除で、天気の助言が撤回され、今日の一覧から天気が消える
- 近い2つの世帯が同じ地点になり、取得が1回で済む。使われない地点の予報が消える
- オーナー以外の位置の変更が 403 になる

### クライアントのテスト（アプリ担当）
- 天気の表示（古い予報の表示・予報がないとき）、`plantAdvice` の表示、オーナー以外に設定の操作が出ないこと

### 性能
- 今日やること一覧に天気と `plantAdvice` を加えたあとも、タスク 20.3 の性能のテスト（`make test-perf`）で目標（p95 300ms）を満たすことを確かめる

## セキュリティ
- **位置の扱い**：保存するのは丸めた位置だけである。アプリは、端末の正確な位置をサーバーに送るが、サーバーは丸めてから保存し、ログにも丸める前の値を出さない（要件1-3）。
- **公開の範囲**：世帯の位置は、世帯の取得（`GET /households`）でメンバーにだけ返す（要件9-4）。予報のテーブルは世帯を含まないので、ほかの世帯の位置は漏れない。
- **地名の検索**：認証を必須にし、入力の長さを100文字までに制限する。外部への問い合わせなので、同じユーザーの連続した検索は、アプリ側で入力の間を空けてから送る（入力のたびに送らない）。
- **外部への送信**：Open-Meteo に送るのは、丸めた地点と地名の検索語だけで、ユーザーや世帯を特定する情報は送らない。
