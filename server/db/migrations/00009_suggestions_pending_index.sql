-- 世帯の未回答の提案を探すためのインデックス（weather-advice のタスク 5.2、要件9-2）
--
-- 天気の助言は、屋外の植物ごとに毎日作られ、その日のうちに撤回・見送り・期限切れになる。
-- 提案の表はすべての世帯の過去の助言で伸び続けるが、未回答（pending）の提案はどの時点でも少ない。
-- 今日やること一覧（ListActiveTaskSuggestions・ListPlantAdvice）、提案の一覧（ListActiveSuggestions）、
-- 撤回（RetractSuggestions・RetractPlantSuggestions・RetractProviderSuggestions）は、どれも世帯の未回答の提案を探すので、
-- 未回答の行だけの部分インデックスにして、表の大きさによらず速く引けるようにする。

-- +goose Up
CREATE INDEX suggestions_pending_idx ON suggestions (household_id, valid_from) WHERE status = 'pending';

-- +goose Down
DROP INDEX suggestions_pending_idx;
