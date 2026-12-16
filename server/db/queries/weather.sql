-- name: ListWeatherPoints :many
-- 地点がある世帯の、重複のない地点の一覧
SELECT DISTINCT weather_lat::numeric AS lat, weather_lon::numeric AS lon
FROM households
WHERE weather_lat IS NOT NULL
ORDER BY lat, lon;

-- name: ListHouseholdIDsAtPoint :many
SELECT id FROM households
WHERE weather_lat = sqlc.arg(lat)::numeric AND weather_lon = sqlc.arg(lon)::numeric
ORDER BY id;

-- name: ListForecastDays :many
SELECT * FROM weather_forecasts
WHERE grid_lat = sqlc.arg(lat)::numeric AND grid_lon = sqlc.arg(lon)::numeric
ORDER BY forecast_date;

-- name: ListForecastDaysForUpdate :many
-- 置き換えの前に、前の予報を読む（行をロックし、同時の置き換えと順番をつける）
SELECT * FROM weather_forecasts
WHERE grid_lat = sqlc.arg(lat)::numeric AND grid_lon = sqlc.arg(lon)::numeric
ORDER BY forecast_date
FOR UPDATE;

-- name: DeleteForecastDays :exec
DELETE FROM weather_forecasts
WHERE grid_lat = sqlc.arg(lat)::numeric AND grid_lon = sqlc.arg(lon)::numeric;

-- name: InsertForecastDay :one
INSERT INTO weather_forecasts (
  grid_lat, grid_lon, forecast_date, provider, fetched_at,
  weather_code, temp_max_c, temp_min_c, precipitation_mm, precip_probability,
  humidity_mean, humidity_min, uv_index_max, shortwave_sum_mj, sunshine_hours, wind_max_ms, gust_max_ms
) VALUES (
  sqlc.arg(grid_lat)::numeric, sqlc.arg(grid_lon)::numeric, sqlc.arg(forecast_date), sqlc.arg(provider), sqlc.arg(fetched_at),
  sqlc.narg(weather_code), sqlc.narg(temp_max_c), sqlc.narg(temp_min_c), sqlc.narg(precipitation_mm), sqlc.narg(precip_probability),
  sqlc.narg(humidity_mean), sqlc.narg(humidity_min), sqlc.narg(uv_index_max), sqlc.narg(shortwave_sum_mj), sqlc.narg(sunshine_hours),
  sqlc.narg(wind_max_ms), sqlc.narg(gust_max_ms)
)
RETURNING *;

-- name: PruneForecasts :execrows
-- before より前の日の予報と、どの世帯も使っていない地点の予報を消す
DELETE FROM weather_forecasts f
WHERE f.forecast_date < sqlc.arg(before)
   OR NOT EXISTS (
     SELECT 1 FROM households h
     WHERE h.weather_lat = f.grid_lat AND h.weather_lon = f.grid_lon
   );
