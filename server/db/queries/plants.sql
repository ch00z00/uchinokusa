-- name: ListPlants :many
-- pattern は '%検索語%'（検索語の % と _ はエスケープ済み）。検索しないときは '%'
-- next_task は、有効なタスク（一時停止・削除したものを除く）のうち、次回予定日がいちばん近いタスク（要件5-4）。
-- 同じ日に複数あれば、先に作ったものにする。タスクがなければ next_due_on・next_due_kind・next_due_custom_name は NULL
SELECT sqlc.embed(plants), species.name_ja AS species_name,
  next_task.next_due_on, next_task.kind AS next_due_kind, next_task.custom_name AS next_due_custom_name
FROM plants
LEFT JOIN species ON species.id = plants.species_id
LEFT JOIN care_tasks AS next_task ON next_task.id = (
  SELECT care_tasks.id FROM care_tasks
  WHERE care_tasks.plant_id = plants.id AND care_tasks.status = 'active' AND care_tasks.deleted_at IS NULL
  ORDER BY care_tasks.next_due_on, care_tasks.created_at, care_tasks.id
  LIMIT 1
)
WHERE plants.household_id = sqlc.arg(household_id)
  AND (plants.archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (sqlc.narg(location_id)::uuid IS NULL OR plants.location_id = sqlc.narg(location_id)::uuid)
  AND plants.name_search LIKE sqlc.arg(pattern)::text
ORDER BY plants.created_at, plants.id;

-- name: GetPlant :one
-- 項目は ListPlants と同じ
SELECT sqlc.embed(plants), species.name_ja AS species_name,
  next_task.next_due_on, next_task.kind AS next_due_kind, next_task.custom_name AS next_due_custom_name
FROM plants
LEFT JOIN species ON species.id = plants.species_id
LEFT JOIN care_tasks AS next_task ON next_task.id = (
  SELECT care_tasks.id FROM care_tasks
  WHERE care_tasks.plant_id = plants.id AND care_tasks.status = 'active' AND care_tasks.deleted_at IS NULL
  ORDER BY care_tasks.next_due_on, care_tasks.created_at, care_tasks.id
  LIMIT 1
)
WHERE plants.id = $1 AND plants.household_id = $2;

-- name: GetPlantHouseholdID :one
-- 植物の ID だけで呼ばれる API（/plants/{id}）で、権限を確かめる世帯を探す
SELECT household_id FROM plants WHERE id = $1;

-- name: CreatePlant :one
-- 置き場所は (location_id, household_id) の外部キーで、同じ世帯のものに限られる
INSERT INTO plants (household_id, name, name_search, species_id, species_free_text, location_id, acquired_on)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: UpdatePlant :one
-- name・name_search は NULL なら変えない。ほかの項目は set_* が true のときだけ変える（NULL を入れると未設定に戻る）
-- 種類は、マスタと自由入力をまとめて置き換える
UPDATE plants SET
  name              = COALESCE(sqlc.narg(name)::text, name),
  name_search       = COALESCE(sqlc.narg(name_search)::text, name_search),
  species_id        = CASE WHEN sqlc.arg(set_species)::boolean THEN sqlc.narg(species_id)::uuid ELSE species_id END,
  species_free_text = CASE WHEN sqlc.arg(set_species)::boolean THEN sqlc.narg(species_free_text)::text ELSE species_free_text END,
  location_id       = CASE WHEN sqlc.arg(set_location)::boolean THEN sqlc.narg(location_id)::uuid ELSE location_id END,
  acquired_on       = CASE WHEN sqlc.arg(set_acquired_on)::boolean THEN sqlc.narg(acquired_on)::date ELSE acquired_on END
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id)
RETURNING id;

-- name: SetPlantArchived :one
-- アーカイブし直しても、最初にアーカイブした日時を残す
UPDATE plants SET
  archived_at = CASE WHEN sqlc.arg(archived)::boolean THEN COALESCE(archived_at, now()) END
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id)
RETURNING id;

-- name: DeletePlant :execrows
-- タスク・記録・メモ・提案は、外部キーの ON DELETE CASCADE でいっしょに消える（要件5-7）
DELETE FROM plants WHERE id = $1 AND household_id = $2;

-- name: ListAdviceHouseholdIDs :many
-- アーカイブしていない植物のある世帯（日次の助言の対象。世帯ごとに評価して、まとめた助言を1件にするため。ID の順）
SELECT DISTINCT household_id FROM plants WHERE archived_at IS NULL ORDER BY household_id;

-- name: ListHouseholdActivePlantIDs :many
-- 世帯の、アーカイブしていない植物（天気の助言の対象。作った順）
SELECT id FROM plants WHERE household_id = $1 AND archived_at IS NULL ORDER BY created_at, id;
