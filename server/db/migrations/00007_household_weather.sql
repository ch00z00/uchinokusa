-- 世帯の天気の地点と状態（weather-advice のタスク 1.2、設計の判断2、docs/decisions/0040）
--
-- 天気の地点は、世帯の地域（都道府県・市区町村）から自動で引き、0.1度（約10km）に丸めて持つ。
-- 「見つからない」「引き直しを待っている」は地域だけからは決まらないので、状態を列に持つ。
-- 地点は、状態が active のとき、かつそのときだけある。
-- 緯度・経度は numeric(4, 1) にし、浮動小数点の誤差で同じ地点が別の値にならないようにする。
-- 予報のテーブル（weather_forecasts）は、タスク 2.1 で別のマイグレーションとして作る。

-- +goose Up
ALTER TABLE households
  ADD COLUMN weather_status      text NOT NULL DEFAULT 'region_incomplete',
  ADD COLUMN weather_lat         numeric(4, 1),
  ADD COLUMN weather_lon         numeric(4, 1),
  ADD COLUMN weather_resolved_at timestamptz, -- 最後に地点を引いた日時（見つからなかった場合も入れる）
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

-- 地点ごとの世帯を探す（予報が変わった地点の世帯を評価する）
CREATE INDEX households_weather_point_idx ON households (weather_lat, weather_lon) WHERE weather_lat IS NOT NULL;
-- 引き直しを待っている世帯を探す（weather-fetch のジョブ）
CREATE INDEX households_weather_pending_idx ON households (id) WHERE weather_status = 'pending';

-- すでに地域がそろっている世帯（開発の DB を含む）は、引き直しを待つ状態にし、あとで地点を引く
UPDATE households SET weather_status = 'pending'
  WHERE coalesce(region_prefecture, '') <> '' AND coalesce(region_city, '') <> '';

-- +goose Down
DROP INDEX households_weather_pending_idx;
DROP INDEX households_weather_point_idx;
ALTER TABLE households
  DROP CONSTRAINT households_weather_range_check,
  DROP CONSTRAINT households_weather_point_check,
  DROP CONSTRAINT households_weather_status_check,
  DROP COLUMN weather_resolved_at,
  DROP COLUMN weather_lon,
  DROP COLUMN weather_lat,
  DROP COLUMN weather_status;
