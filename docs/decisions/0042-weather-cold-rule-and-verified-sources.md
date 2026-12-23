# 0042. 寒さは「屋外で今日の最低気温が 10℃ 未満なら室内に取り込む」規則にし、暑さは 35℃ のままにする

- 状態：採用
- 日付：2026-12-22
- 関連：weather-advice のタスク 3.1・4.4、設計の WeatherAdvisor・WeatherRules、要件6-1・6-5・8-1・8-2
- 前提：0041（天気の助言のしきい値）

## 背景
- 0041 では、ページを読む道具がすべて断られたため、出典の引用は検索結果の要約から取っていた。2026-12-22 に、ページを読むエージェントで出典のページの本文を確かめ直し、足りない値の出典も探した
- 15 ページのうち 12 ページを読めた。読めなかったのは、サントリー（403）、University of Minnesota（403）、気象庁の別のページ（404）
- 寒さの規則は、設計では「今日・明日の最低気温が、種類の最低温度 ＋ 余裕に近づいたら」の形だった。「余裕」の出典は見つからなかった。代わりに、観葉植物全体について「夜の気温が 50°F（約 10℃）を下回ったら室内に戻す」という出典が、複数の大学の園芸の情報で見つかった

## 決定
1. **寒さ（`cold_outdoor`）：屋外で、今日の最低気温が 10℃ 未満なら、室内に取り込むよう助言する**（2026-12-22、ユーザーと決めた）
   - 設計の「種類の最低温度 ＋ 余裕」の形はやめる。種類の耐寒性（`min_temp_c`）は使わない
   - 対象は、植物マスタで「冬は室内で管理する」と出典で確かめた種類だけにする（2026-12-22、ユーザーと決めた）。出典が観葉植物（houseplants）についての文なので、寒さに強い種類（ユーカリ、植物マスタのシェフレラなど）・植物マスタにない種類・種類が未設定の植物には出さない
   - 冬の期間（12〜2月）は出さない。同じ期間は、冬の取り込みの警告（要件10）が毎日示す
   - 出典は「下回ったら（drop below）」「50°F 前後まで下がり始めたら（dip … to around 50°F）」と書く。50°F は 10.0℃ なので、条件は「最低気温 < 10℃」にする
   - 出典は「夜の気温が続けて」と書くが、規則は1日の予報で出す（暑さと同じ理由。今日やることへの助言は今日だけ有効）
   - 窓際の冷え込み（`cold_window`）は、今回も外の気温の数値の出典がないので作らない
2. **暑さ（`heat_outdoor`）：35℃ のままにする**（2026-12-22、ユーザーと決めた）
   - 出典のサントリーのページは、今回も 403 で読めず、本文では確かめられていない
   - 本文で確かめられた出典は Oregon State の 90°F（約 32℃）だが、「長く続くと（sustained for long periods）」の条件つきで、1日の予報で出す今の規則とはずれる。助言が出る日が増えることも考え、値は変えない
   - 行動（日陰に移す）の出典は、Oregon State・Iowa State・サカタのタネの本文で確かめられた
3. **風（`wind_outdoor`）：15 m/s のまま**。気象庁の本文で区分を確かめた。0041 の引用の言葉は、ページの文と違っていたので直す（下の「0041 の引用の訂正」）
4. **雨・湿度・日差し・窓際の冷え込みは、今回も規則を作らない**（下の「まだ使えない値」）

## 出典
確かめた日はすべて 2026-12-22。「本文で確認」はページの本文を読んで確かめたもの。

### 寒さ（10℃）
- Iowa State University Extension and Outreach「How and when do I bring my houseplants back indoors for the winter?」（2026-10-01 更新）：https://yardandgarden.extension.iastate.edu/faq/how-and-when-do-i-bring-my-houseplants-back-indoors-winter （本文で確認）
  - 「When nighttime temperatures start to dip consistently to around 50°F, it's time to bring plants back indoors.」
  - 「Move houseplants back indoors when nighttime temperatures dip consistently into 50s°F.」
- University of Illinois Extension「Take your houseplants on a summer vacation to the patio」（2025-05-30）：https://extension.illinois.edu/blogs/flowers-fruits-and-frass/2025-05-30-take-your-houseplants-summer-vacationto-patio （本文で確認）
  - 「Houseplants should be moved back indoors once nighttime temperatures drop below 50°F.」
- 参考：Purdue University（2016）は「before the outdoor temperature drops to 55 F」（約 13℃）。Penn State Extension も 50°F だが、ページの本文は読めず、要約からの引用
- いずれも米国の大学の園芸の情報。日本の公的機関・専門書の数値は見つかっていない

### 暑さ（35℃、行動）
- Oregon State University Extension「EM 9556」（2021-06 発行、2026 見直し）（本文で確認）
  - 「When temperatures above 90°F are sustained for long periods, plant growth is slowed, and some plants begin to show signs of stress.」
  - 「Move containers where they get shade.」
- Iowa State University Extension and Outreach「Managing the Garden in Extreme Heat」（2023-07 見直し）（本文で確認）
  - 「For plants in containers, move them to a shady spot during the heat wave.」
  - 「Once temperatures exceed 86°F, the growth rate of most plants begins to slow.」
- サカタのタネ「2023年園芸に関する調査結果の報告 みんなの暑さ対策をご紹介」（2024年5月）：https://sakata-netshop.com/email/2024/20240531engeicghosa/20240531engeihot2.pdf （本文で確認）
  - サカタのタネ自身の解説：「鉢植えの場合は家の陰など直射日光が当たらない場所へ移動してあげるのがおすすめです。日中だけでなく西日にも注意してあげてください。」
  - 0041 の引用「鉢栽培の場合は日かげに移動する」は、アンケートの回答をまとめた見出しで、サカタのタネの解説ではなかった
  - ℃ の値はない
- サントリーの 35℃ のページ（https://www.suntory.co.jp/flower/asuhana/93.html）：403 で読めず、本文では確かめられていない
- 農林水産省「花きにおける高温対策」：温度の値はなく、遮光は施設栽培の話だった

### 風（15 m/s）
- 気象庁「風の強さと吹き方」（予報用語）：https://www.jma.go.jp/jma/kishou/know/yougo_hp/kaze.html （本文で確認）
  - 強い風：「風速が15m/s以上20m/s未満の風。」
  - 風速：「10分間平均風速を指し、毎秒×.×ｍ、または×.× m/sと表す。」
  - 瞬間風速：「風速計の測定値（0.25秒間隔）を3秒間平均した値（測定値12個の平均値）。」
- 東京消防庁（ページが移っていた）：http://www.tfd.metro.tokyo.lg.jp/lfe/bou_topic/kaze.html （本文で確認）
  - 「強風や突風が予想されるときは、ベランダの植木鉢や物干し竿など飛ばされるおそれがあるものは、室内に取り込んでおく。」

### まだ使えない値
| 値 | 見つかったこと | 規則に使えない理由 |
|---|---|---|
| 雨（鉢植え） | RHS「How to water containers」：「Light rain and short showers are unlikely to wet the compost more than a few centimetres down, so watering may still be needed even if it has rained recently.」（本文で確認） | 「何 mm 降れば水やりが要らないか」の数値がない |
| 湿度 | Iowa State 40〜50%、UNH 40〜60%、Purdue 35〜45%（検索結果の要約） | **室内の湿度**の話で、予報の外の湿度とは違う |
| 日差し | 屋外に出すときは日陰から慣らす（複数の大学、検索結果の要約） | 数値（UV 指数など）がない |
| 窓際の冷え込み | 夜は窓から離す | 外の気温の数値がない |

## 0041 の引用の訂正
- 気象庁：0041 の「平均風速は 10 分間の平均、瞬間風速は 3 秒間の平均です」と「瞬間風速は平均風速の約1.5倍、ときに3倍を超える」は、ページにない文だった。意味は上の本文の定義と合っているので、0041 の決定（平均風速と比べる）は変えない
- 東京消防庁：URL が移っていた。引用は本文と同じだった
- サカタのタネ：0041 の引用は、アンケートの回答の見出しだった。行動の出典は、上のサカタのタネ自身の解説と、Oregon State・Iowa State にする
- サントリー：今回も本文では確かめられていない

## トレードオフ
- 寒さの助言は、種類ごとの耐寒性ではなく、観葉植物全体の 10℃ で出す。出典があるのはこの形で、種類ごとの余裕を推測で決めるより、出典どおりの形を選んだ。そのかわり、「冬は室内で管理する」と確かめられない種類には、寒い日でも助言が出ない
- 暑さの 35℃ は、本文で確かめられた出典がないまま使い続ける。本文で確かめられた値（90°F）は条件が違うため、ユーザーと決めて変えなかった

## 残る課題
- **冬は室内で管理する種類**：植物マスタの出典（みんなの趣味の園芸）には、多くの種類で「春から秋に戸外やベランダなどに置いた株は、冬は室内に取り込みます。」とある一方、シェフレラは「東京以西なら冬でも戸外で冬越しする」とある。植物マスタに「冬は室内で管理する」（`winter_indoor`）を足し、出典の文で値を入れる（weather-advice タスク 8.1）
- **冬の取り込みの警告**（ユーザーの要望、2026-12-22）：冬の期間は、気象庁「時に関する用語」（https://www.jma.go.jp/jma/kishou/know/yougo_hp/toki.html 、2026-12-22 に本文で確認）の「冬：12月から２月までの期間。」による。要件10・タスク 8.3・8.4
- サントリーの 35℃ は、ページの本文を確かめる手段ができたら確かめ直す
- 雨・湿度・日差し・窓際の冷え込みの出典は、`docs/backlog.md` のとおり探し続ける
