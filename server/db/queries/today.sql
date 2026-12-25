-- name: ListDueTasks :many
-- 今日やること一覧（要件9-1）：予定日が今日以前の、有効なタスク（一時停止・削除を除く）で、アーカイブしていない植物のもの
-- 期限切れの古いものから並べる。care_tasks (household_id, status, next_due_on) のインデックスを使う
SELECT sqlc.embed(care_tasks), plants.name AS plant_name, plants.location_id, locations.name AS location_name
FROM care_tasks
JOIN plants ON plants.id = care_tasks.plant_id
LEFT JOIN locations ON locations.id = plants.location_id
WHERE care_tasks.household_id = $1 AND care_tasks.status = 'active' AND care_tasks.deleted_at IS NULL
  AND care_tasks.next_due_on <= sqlc.arg(today)::date AND plants.archived_at IS NULL
ORDER BY care_tasks.next_due_on, plants.name, care_tasks.kind, care_tasks.id;

-- name: GetNextTask :one
-- 今日やることがないときの、直近の次の予定（要件9-6）。対象のタスクは ListDueTasks と同じ
SELECT sqlc.embed(care_tasks), plants.name AS plant_name, plants.location_id, locations.name AS location_name
FROM care_tasks
JOIN plants ON plants.id = care_tasks.plant_id
LEFT JOIN locations ON locations.id = plants.location_id
WHERE care_tasks.household_id = $1 AND care_tasks.status = 'active' AND care_tasks.deleted_at IS NULL
  AND care_tasks.next_due_on > sqlc.arg(today)::date AND plants.archived_at IS NULL
ORDER BY care_tasks.next_due_on, plants.name, care_tasks.kind, care_tasks.id
LIMIT 1;

-- name: ListActiveTaskSuggestions :many
-- タスクへの、今日の時点で有効な「やらない方がよい」「条件つき」の提案（要件9-4）。採用・見送り・期限切れは除く
SELECT * FROM suggestions
WHERE household_id = $1 AND task_id = ANY(sqlc.arg(task_ids)::uuid[])
  AND status = 'pending' AND kind IN ('avoid', 'conditional')
  AND valid_from <= sqlc.arg(today)::date AND (valid_until IS NULL OR valid_until >= sqlc.arg(today)::date)
ORDER BY created_at, id;

-- name: GetTodayWeather :one
-- 今日やること一覧の今日の天気（weather-advice 要件3）：世帯の地点の、今日の保存済みの予報。
-- 地点がない（active でない）、または今日の予報がなければ行がない。weather_forecasts の主キー（地点・日付）で引く
SELECT households.region_prefecture, households.region_city, sqlc.embed(weather_forecasts)
FROM households
JOIN weather_forecasts ON weather_forecasts.grid_lat = households.weather_lat AND weather_forecasts.grid_lon = households.weather_lon
  AND weather_forecasts.forecast_date = sqlc.arg(today)::date
WHERE households.id = $1;

-- name: ListPlantAdvice :many
-- タスクに結びつかない、今日の時点で有効な未回答の提案と植物名（weather-advice 要件7-4）。
-- タスクを作る提案（create_task）は、採用の操作がある植物の画面の提案で扱うので除く。アーカイブした植物の提案も除く
SELECT sqlc.embed(suggestions), plants.name AS plant_name
FROM suggestions
JOIN plants ON plants.id = suggestions.plant_id
WHERE suggestions.household_id = $1 AND suggestions.task_id IS NULL AND suggestions.action <> 'create_task'
  AND suggestions.status = 'pending' AND plants.archived_at IS NULL
  AND suggestions.valid_from <= sqlc.arg(today)::date AND (suggestions.valid_until IS NULL OR suggestions.valid_until >= sqlc.arg(today)::date)
ORDER BY suggestions.created_at, suggestions.id;

-- name: ListHouseholdAdvice :many
-- 今日やること一覧のまとめた助言（weather-advice 要件11-1・11-2）：今日有効な未回答のまとめた助言と、その対象の植物。
-- アーカイブした植物と、一覧を読むメンバーが今日まで非表示にしている植物を除く。助言は作った順、植物は名前の順
SELECT sqlc.embed(suggestions), plants.id AS plant_id_target, plants.name AS plant_name
FROM suggestions
JOIN suggestion_targets t ON t.suggestion_id = suggestions.id
JOIN plants ON plants.id = t.plant_id
WHERE suggestions.household_id = sqlc.arg(household_id) AND suggestions.group_key IS NOT NULL AND suggestions.status = 'pending'
  AND suggestions.valid_from <= sqlc.arg(today)::date AND (suggestions.valid_until IS NULL OR suggestions.valid_until >= sqlc.arg(today)::date)
  AND plants.archived_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM advice_hides h
    WHERE h.user_id = sqlc.arg(user_id) AND h.plant_id = t.plant_id AND h.group_key = suggestions.group_key
      AND h.hidden_until >= sqlc.arg(today)::date
  )
ORDER BY suggestions.created_at, suggestions.id, plants.name, plants.id;
