# 0039. 天気の提供元は Open-Meteo で始め、差し替えられるようにアダプターの後ろに置く

- 状態：採用
- 日付：2026-12-14
- 関連：`.kiro/specs/weather-advice/`（要件2-7・2-8、設計の判断1）
- 改訂：2026-12-16 の 0040 で、Geocoding API は、利用者の地名の検索ではなく、世帯の地域から地点を引くために使うことになった（地名の検索の API はなくした）
- 前提：Phase 2（天気の助言）。MVP の要件定義書では「Open-Meteo **など**」と例に挙げていただけで、比べて決めた記録がなかった

## 背景
- 天気の助言には、日ごとの降水量・降水確率・湿度・日差し・気温・風が要る
- 世帯の位置を地名から選ぶため、地名の検索もあるとよい
- 費用をかけない方針（Apple Developer Program の費用を理由に、MVP のリリースを見送ったほど）なので、無料で使えることが前提になる

## 比べたもの（2026-12-14 に各社の資料で確かめた）
| 提供元 | 無料の範囲 | 商用での利用 | 長所 | 短所 |
|---|---|---|---|---|
| Open-Meteo | 1日1万回未満・1時間5千回・1分600回。キーも登録も不要 | 無料の枠は商用でない使い方だけ。「個人または非営利の、サブスクリプションも広告もないアプリ」が例 | 必要な項目がそろう。地名の検索の API がある。日本は気象庁のモデル（MSM）を使う | 稼働の保証がない。座標から地名を引く API がない |
| MET Norway | 無料（過度な負荷をかけないこと） | 商用でも無料（CC BY 4.0） | 公的機関で長く続いている | 使う前に人が規約を読んで同意する必要がある（2026-11-05 改定）。連絡先つきの User-Agent が要る。降水確率は地域による。地名の検索がない |
| OpenWeatherMap | 1日1,000回まで無料、超えると従量課金 | 可 | 情報が多い | カードの登録が要る。版（3.0／4.0）の移り変わりがはっきりしない |
| Apple WeatherKit | Apple Developer Program の会員なら月50万回 | 可 | Phase 5 で会員になれば追加の費用がない | 会員になるまで使えない。Android から使えることを英語の資料で確かめられなかった |
| WeatherAPI.com／Tomorrow.io | 月10万回ほど／1日500回 | 資料でははっきりしない | — | 利用条件を確かめきれなかった |
| 気象庁の JSON | 無料 | 不明 | 日本の公式の予報 | 正式な API ではなく、仕様の保証がない。湿度・日差しがない |

## 決定
1. **Open-Meteo の Forecast API と Geocoding API を使う**
   - キーも登録も要らないので、ローカルの開発とテストがすぐ始められる
   - 助言に要る項目と地名の検索が、1つの提供元でそろう
2. **提供元は `app.WeatherProvider` のインターフェースの後ろに置く**（実装は `internal/adapter/openmeteo`）
   - 保存する予報は、提供元によらない形（`domain.WeatherDay`）にする。取れない項目は nil にし、その項目を使う助言は出さない
   - 地名の検索もサーバーを経由させ、アプリが提供元を知らないようにする
3. **帰属の表示**
   - 天気を表示する場所の近くに「Weather data by Open-Meteo.com」のリンク（CC BY 4.0）
   - 地名の検索には「Location data based on GeoNames」

## 見直すとき
- **Phase 5 で公開する前**：Open-Meteo の「商用でない使い方」に当てはまるかを確かめ直す（個人が公開する無料・広告なしのアプリは例に近いが、言い切れない。必要なら問い合わせる）。日本の予報に使われる気象庁のデータの利用規約もあわせて確かめる
- **海外に広げるとき、または無料の枠に当てはまらなくなったとき**：Google の Weather API、MET Norway、Open-Meteo の有料プランなどと比べて見直す（ユーザーの方針、2026-12-14）

## 出典
- Open-Meteo：https://open-meteo.com/en/terms 、https://open-meteo.com/en/licence 、https://open-meteo.com/en/docs 、https://open-meteo.com/en/docs/geocoding-api
- MET Norway：https://docs.api.met.no/doc/FAQ 、https://docs.api.met.no/doc/TermsOfService
- OpenWeatherMap：https://openweathermap.org/price
- Apple WeatherKit：https://developer.apple.com/weatherkit/get-started/
- Tomorrow.io：https://support.tomorrow.io/hc/en-us/articles/20273728362644-Free-API-Plan-Rate-Limits
