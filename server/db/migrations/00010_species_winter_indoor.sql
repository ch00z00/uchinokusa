-- 植物マスタに「冬は室内で管理する」を加える（weather-advice のタスク 8.1、要件10-4、docs/decisions/0042）
--
-- 出典（みんなの趣味の園芸など）で「冬は室内に取り込みます」などと確かめた種類だけ true にする。
-- わからない種類は NULL のまま。「冬は室内でなくてよい」は出典にない値なので、false は入れない。
-- 屋外の寒さの助言と、冬の取り込みの警告は、true の種類だけに出す。

-- +goose Up
ALTER TABLE species ADD COLUMN winter_indoor boolean CHECK (winter_indoor IS NOT FALSE);

-- +goose Down
ALTER TABLE species DROP COLUMN winter_indoor;
