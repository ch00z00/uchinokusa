-- name: CreateHouseholdWithOwner :one
-- 世帯と、作成したユーザーのオーナーのメンバーシップを、1つの文で作る（片方だけができることがない）
WITH h AS (
  INSERT INTO households (name, region_prefecture, region_city, weather_status)
  VALUES (sqlc.arg(name), sqlc.narg(region_prefecture), sqlc.narg(region_city), sqlc.arg(weather_status))
  RETURNING *
), m AS (
  INSERT INTO memberships (household_id, user_id, role)
  SELECT h.id, sqlc.arg(owner_id), 'owner' FROM h
)
SELECT * FROM h;

-- name: ListHouseholdsByUser :many
SELECT sqlc.embed(households), memberships.role
FROM households
JOIN memberships ON memberships.household_id = households.id
WHERE memberships.user_id = $1
ORDER BY households.created_at, households.id;

-- name: GetHouseholdForUpdate :one
-- 世帯の変更の前に、行をロックして今の地域を読む（地域が変わったかを判定し、同時の変更と順番をつける）
SELECT * FROM households WHERE id = $1 FOR UPDATE;

-- name: UpdateHousehold :one
-- name は NULL なら変えない。地域は set_* が true のときだけ変える（NULL を入れると未設定に戻る）。
-- reset_weather が true のとき（地域が変わったとき）は、天気の地点を消して、状態を weather_status にする
UPDATE households SET
  name              = COALESCE(sqlc.narg(name), name),
  region_prefecture = CASE WHEN sqlc.arg(set_prefecture)::boolean THEN sqlc.narg(region_prefecture) ELSE region_prefecture END,
  region_city       = CASE WHEN sqlc.arg(set_city)::boolean THEN sqlc.narg(region_city) ELSE region_city END,
  weather_status      = CASE WHEN sqlc.arg(reset_weather)::boolean THEN sqlc.arg(weather_status)::text ELSE weather_status END,
  weather_lat         = CASE WHEN sqlc.arg(reset_weather)::boolean THEN NULL ELSE weather_lat END,
  weather_lon         = CASE WHEN sqlc.arg(reset_weather)::boolean THEN NULL ELSE weather_lon END,
  weather_resolved_at = CASE WHEN sqlc.arg(reset_weather)::boolean THEN NULL ELSE weather_resolved_at END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteHousehold :exec
-- 配下のデータ（メンバー・招待・置き場所・植物・タスク・記録・メモ・提案など）は ON DELETE CASCADE で消える
DELETE FROM households WHERE id = $1;

-- name: GetHousehold :one
SELECT * FROM households WHERE id = $1;

-- name: SetHouseholdWeatherPlace :one
-- 地域から引いた天気の地点と状態を書く（weather-advice タスク 2.3）。
-- 引き当てを待っている（pending）世帯で、地域が引き当てを始めたときのままの場合だけ書く。
-- 引き当ての間に地域がまた変わったら、行は返らない（古い結果で上書きしない）。
UPDATE households
SET weather_status = sqlc.arg(weather_status),
    weather_lat = sqlc.narg(weather_lat),
    weather_lon = sqlc.narg(weather_lon),
    weather_resolved_at = now()
WHERE id = sqlc.arg(id)
  AND weather_status = 'pending'
  AND region_prefecture IS NOT DISTINCT FROM sqlc.narg(region_prefecture)
  AND region_city IS NOT DISTINCT FROM sqlc.narg(region_city)
RETURNING *;

-- name: ListPendingWeatherHouseholds :many
-- 位置の引き当てを待っている世帯を、古い順に上限まで返す（天気の取得のジョブが引き直す。weather-advice タスク 2.4）
SELECT * FROM households
WHERE weather_status = 'pending'
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit)::int;
