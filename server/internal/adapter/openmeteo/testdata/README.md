# テスト用の固定の応答

2026-12-16〜17 に、実際の Open-Meteo の API から取った応答である。

- `forecast_two_points.json`：予報（`/v1/forecast`）に、2つの地点（東京・札幌）をまとめて問い合わせた応答。そのまま保存した
- `geocoding.json`：地名の検索（`/v1/search?language=ja&countryCode=JP&count=20`）の応答の `results` を、検索語ごとにまとめたもの。使う項目だけに縮めた。結果のなかった検索語（「世田谷区」「府中市」「軽井沢町」「横浜市港北区」「横浜市港北」など）は載せていない（テストのサーバーは、載っていない検索語に結果なしを返す）

地名のデータは GeoNames（https://www.geonames.org/）にもとづき、CC BY 4.0 で提供されている。
天気のデータは Open-Meteo.com（https://open-meteo.com/）による。
