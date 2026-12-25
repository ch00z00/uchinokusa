-- まとめた助言と、メンバーごとの非表示（weather-advice のタスク 8.2、要件11）
--
-- 屋外の助言（暑さ・風など）は、規則ごとに世帯に1件にまとめ、あてはまる植物を suggestion_targets に持つ。
-- まとめた助言は植物を持たない（plant_id は NULL）。重複防止のキーは「まとめの鍵:日付」で、世帯でその日に1件になる。
-- まとめた助言の見送りは、提案の状態を変えず、見送ったメンバーの非表示（advice_hides）にする。
-- 植物ごとに持つので、同じ日に対象が増えれば、増えた植物だけを見送ったメンバーにも示せる。

-- +goose Up
ALTER TABLE suggestions ADD COLUMN group_key text,
  ADD CONSTRAINT suggestions_group_has_no_plant CHECK (group_key IS NULL OR (plant_id IS NULL AND task_id IS NULL));

CREATE TABLE suggestion_targets (
  suggestion_id uuid NOT NULL REFERENCES suggestions (id) ON DELETE CASCADE,
  plant_id      uuid NOT NULL,
  household_id  uuid NOT NULL,
  PRIMARY KEY (suggestion_id, plant_id),
  FOREIGN KEY (plant_id, household_id) REFERENCES plants (id, household_id) ON DELETE CASCADE
);

CREATE TABLE advice_hides (
  user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  household_id uuid NOT NULL,
  plant_id     uuid NOT NULL,
  group_key    text NOT NULL, -- 例：weather:heat_outdoor
  hidden_until date NOT NULL,  -- この日まで、このメンバーに、この植物を示さない
  PRIMARY KEY (user_id, plant_id, group_key),
  FOREIGN KEY (plant_id, household_id) REFERENCES plants (id, household_id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE advice_hides;
DROP TABLE suggestion_targets;
ALTER TABLE suggestions DROP CONSTRAINT suggestions_group_has_no_plant, DROP COLUMN group_key;
