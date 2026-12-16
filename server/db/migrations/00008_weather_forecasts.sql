-- 地点ごとの日ごとの天気予報（weather-advice のタスク 2.1、要件2）
--
-- 予報は、0.1度に丸めた地点（世帯の weather_lat・weather_lon と同じ値）と日付ごとに1行持つ。
-- 地点は世帯をまたいで共有するので、household_id を持たない（植物マスタと同じく、世帯のデータではない）。
-- 世帯から読むときは、必ず世帯の地点で絞る。
-- 提供元が返さない項目は NULL にする。小数の桁は、助言の判断に足りる精度に丸めて保存する。

-- +goose Up
CREATE TABLE weather_forecasts (
  grid_lat           numeric(4, 1) NOT NULL CHECK (grid_lat BETWEEN -90 AND 90),
  grid_lon           numeric(4, 1) NOT NULL CHECK (grid_lon BETWEEN -180 AND 180),
  forecast_date      date NOT NULL,
  provider           text NOT NULL,
  fetched_at         timestamptz NOT NULL,
  weather_code       smallint,
  temp_max_c         numeric(4, 1),
  temp_min_c         numeric(4, 1),
  precipitation_mm   numeric(5, 1),
  precip_probability smallint CHECK (precip_probability BETWEEN 0 AND 100),
  humidity_mean      smallint CHECK (humidity_mean BETWEEN 0 AND 100),
  humidity_min       smallint CHECK (humidity_min BETWEEN 0 AND 100),
  uv_index_max       numeric(4, 2),
  shortwave_sum_mj   numeric(5, 2),
  sunshine_hours     numeric(4, 2),
  wind_max_ms        numeric(4, 1),
  gust_max_ms        numeric(4, 1),
  PRIMARY KEY (grid_lat, grid_lon, forecast_date)
);

-- +goose Down
DROP TABLE weather_forecasts;
