-- name: CreateSuggestion :one
-- 世帯に同じ重複防止のキーの提案があれば（見送ったものも含む）、作らずに行を返さない（要件17-6）
-- ただし、撤回した（expired の）提案なら、新しい内容で未回答に戻して返す（予定日を戻したときに、助言を出し直すため）
INSERT INTO suggestions (
  household_id, plant_id, task_id, provider_id, kind, action, task_kind,
  task_interval_value, task_interval_unit, task_seasonal_intervals, proposed_date, condition_text,
  message_key, message_params, reason_key, reason_params, valid_from, valid_until, dedupe_key
) VALUES (
  sqlc.arg(household_id), sqlc.narg(plant_id), sqlc.narg(task_id), sqlc.arg(provider_id), sqlc.arg(kind), sqlc.arg(action), sqlc.narg(task_kind),
  sqlc.narg(task_interval_value), sqlc.narg(task_interval_unit), sqlc.arg(task_seasonal_intervals), sqlc.narg(proposed_date), sqlc.narg(condition_text),
  sqlc.arg(message_key), sqlc.arg(message_params), sqlc.arg(reason_key), sqlc.arg(reason_params), sqlc.arg(valid_from), sqlc.narg(valid_until), sqlc.arg(dedupe_key)
)
ON CONFLICT (household_id, dedupe_key) DO UPDATE SET
  plant_id = EXCLUDED.plant_id, task_id = EXCLUDED.task_id, provider_id = EXCLUDED.provider_id, kind = EXCLUDED.kind, action = EXCLUDED.action,
  task_kind = EXCLUDED.task_kind, task_interval_value = EXCLUDED.task_interval_value, task_interval_unit = EXCLUDED.task_interval_unit,
  task_seasonal_intervals = EXCLUDED.task_seasonal_intervals, proposed_date = EXCLUDED.proposed_date, condition_text = EXCLUDED.condition_text,
  message_key = EXCLUDED.message_key, message_params = EXCLUDED.message_params, reason_key = EXCLUDED.reason_key, reason_params = EXCLUDED.reason_params,
  valid_from = EXCLUDED.valid_from, valid_until = EXCLUDED.valid_until,
  status = 'pending', responded_by = NULL, responded_at = NULL, created_at = now()
WHERE suggestions.status = 'expired'
RETURNING *;

-- name: RetractSuggestions :many
-- プロバイダの、タスクへの未回答の提案のうち、今回返さなかったもの（キーが keep_keys にないもの）を撤回する
UPDATE suggestions SET status = 'expired'
WHERE household_id = sqlc.arg(household_id) AND provider_id = sqlc.arg(provider_id) AND task_id = sqlc.arg(task_id)
  AND status = 'pending' AND dedupe_key <> ALL(sqlc.arg(keep_keys)::text[])
RETURNING id, plant_id;

-- name: GetSuggestionHouseholdID :one
-- 権限を確かめるため、提案が属する世帯を探す
SELECT household_id FROM suggestions WHERE id = $1;

-- name: LockSuggestion :one
-- 採用・見送りの前に、提案の行をロックする。同時の採用で、タスクを二重に作らないため
SELECT * FROM suggestions WHERE id = $1 AND household_id = $2 FOR UPDATE;

-- name: RespondSuggestion :one
-- ユーザーの対応（採用・見送り）と、対応した人・日時を記録する（要件19-6）
UPDATE suggestions SET status = $2, responded_by = $3, responded_at = now()
WHERE id = $1
RETURNING *;

-- name: ListActiveSuggestions :many
-- その日に有効な（未回答で、有効期間の中の）提案を、作った順に返す。
-- まとめた助言は、メンバーごとの非表示を除いて今日やること一覧で返すので、ここには含めない（weather-advice 要件11）
SELECT * FROM suggestions
WHERE household_id = $1 AND status = 'pending' AND group_key IS NULL
  AND valid_from <= sqlc.arg(on_date)::date AND (valid_until IS NULL OR valid_until >= sqlc.arg(on_date)::date)
ORDER BY created_at, id;

-- name: GetAdviceSpecies :one
-- プロバイダに渡す、植物マスタの種類
SELECT * FROM species WHERE id = $1;

-- name: GetAdviceLocation :one
-- プロバイダに渡す、植物の置き場所
SELECT * FROM locations WHERE id = $1 AND household_id = $2;

-- name: RetractPlantSuggestions :many
-- プロバイダの、植物への未回答の提案のうち、有効期間が valid_from に始まり、今回返さなかったもの（キーが keep_keys にないもの）を撤回する。
-- 日次・天気の更新の評価で使う（weather-advice の判断3）。知らせる順を決めるため、作った順に返す
WITH retracted AS (
  UPDATE suggestions SET status = 'expired'
  WHERE household_id = sqlc.arg(household_id) AND provider_id = sqlc.arg(provider_id) AND plant_id = sqlc.arg(plant_id)
    AND status = 'pending' AND valid_from = sqlc.arg(valid_from) AND dedupe_key <> ALL(sqlc.arg(keep_keys)::text[])
  RETURNING id, plant_id, created_at
)
SELECT id, plant_id FROM retracted ORDER BY created_at, id;

-- name: RetractProviderSuggestions :many
-- 世帯の、プロバイダの未回答の提案をすべて撤回する。世帯の地点がなくなった・変わったときに使う（weather-advice 要件1-5）
WITH retracted AS (
  UPDATE suggestions SET status = 'expired'
  WHERE household_id = sqlc.arg(household_id) AND provider_id = sqlc.arg(provider_id) AND status = 'pending'
  RETURNING id, plant_id, created_at
)
SELECT id, plant_id FROM retracted ORDER BY created_at, id;

-- name: InsertGroupSuggestion :one
-- まとめた助言を作る（weather-advice 要件11-1）。同じキー（まとめの鍵:日付）の行があれば作らずに行を返さない
INSERT INTO suggestions (
  household_id, provider_id, kind, action, task_seasonal_intervals,
  message_key, message_params, reason_key, reason_params, valid_from, valid_until, dedupe_key, group_key
) VALUES (
  sqlc.arg(household_id), sqlc.arg(provider_id), sqlc.arg(kind), sqlc.arg(action), '{}',
  sqlc.arg(message_key), sqlc.arg(message_params), sqlc.arg(reason_key), sqlc.arg(reason_params),
  sqlc.arg(valid_from), sqlc.arg(valid_until), sqlc.arg(dedupe_key), sqlc.arg(group_key)
)
ON CONFLICT (household_id, dedupe_key) DO NOTHING
RETURNING *;

-- name: LockGroupSuggestion :one
-- まとめた助言を作り直す前に、その日の1件の行をロックする
SELECT * FROM suggestions WHERE household_id = $1 AND dedupe_key = $2 AND group_key IS NOT NULL FOR UPDATE;

-- name: RefreshGroupSuggestion :one
-- まとめた助言の内容を新しくし、撤回していたら未回答に戻す。変わったときだけ行を返す（変更通知を出すかを決めるため）
UPDATE suggestions SET
  kind = sqlc.arg(kind), message_key = sqlc.arg(message_key), message_params = sqlc.arg(message_params),
  reason_key = sqlc.arg(reason_key), reason_params = sqlc.arg(reason_params), status = 'pending'
WHERE id = sqlc.arg(id) AND (status <> 'pending' OR kind <> sqlc.arg(kind) OR message_key <> sqlc.arg(message_key)
  OR message_params <> sqlc.arg(message_params) OR reason_key <> sqlc.arg(reason_key) OR reason_params <> sqlc.arg(reason_params))
RETURNING *;

-- name: RemoveGroupTargets :many
-- まとめた助言の対象から、今回あてはまらなかった植物を外す
DELETE FROM suggestion_targets WHERE suggestion_id = sqlc.arg(suggestion_id) AND plant_id <> ALL(sqlc.arg(plant_ids)::uuid[])
RETURNING plant_id;

-- name: AddGroupTargets :many
-- まとめた助言の対象に、あてはまった植物を加える（すでにあれば何もしない）
INSERT INTO suggestion_targets (suggestion_id, plant_id, household_id)
SELECT sqlc.arg(suggestion_id), unnest(sqlc.arg(plant_ids)::uuid[]), sqlc.arg(household_id)
ON CONFLICT DO NOTHING
RETURNING plant_id;

-- name: RetractGroupSuggestions :many
-- プロバイダの、valid_from に始まる未回答のまとめた助言のうち、今回作らなかったもの（キーが keep_keys にないもの）を撤回する
WITH retracted AS (
  UPDATE suggestions SET status = 'expired'
  WHERE household_id = sqlc.arg(household_id) AND provider_id = sqlc.arg(provider_id) AND group_key IS NOT NULL
    AND status = 'pending' AND valid_from = sqlc.arg(valid_from) AND dedupe_key <> ALL(sqlc.arg(keep_keys)::text[])
  RETURNING id, created_at
)
SELECT id FROM retracted ORDER BY created_at, id;

-- name: GetSuggestionScope :one
-- 見送りの権限と扱い（世帯で1つの状態か、メンバーごとの非表示か）を決めるため、提案の世帯とまとめの鍵を探す
SELECT household_id, group_key FROM suggestions WHERE id = $1;

-- name: HideGroupTargets :exec
-- まとめた助言の、いまの対象の植物を、メンバーに hidden_until まで示さない。すでにあれば遅いほうの日にする（weather-advice 要件11-2）
INSERT INTO advice_hides (user_id, household_id, plant_id, group_key, hidden_until)
SELECT sqlc.arg(user_id), t.household_id, t.plant_id, sqlc.arg(group_key), sqlc.arg(hidden_until)
FROM suggestion_targets t WHERE t.suggestion_id = sqlc.arg(suggestion_id)
ON CONFLICT (user_id, plant_id, group_key) DO UPDATE SET hidden_until = GREATEST(advice_hides.hidden_until, EXCLUDED.hidden_until);
