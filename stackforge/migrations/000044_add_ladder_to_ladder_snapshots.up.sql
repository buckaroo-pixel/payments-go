-- Недельный снимок теперь у обеих лестниц: очки додзё ('dojo') и Эло
-- дуэлей ('elo'). Механизм один (seasons, command.Sync — лениво на первом
-- чтении недели, идемпотентно), различается только источник лестницы.
-- DEFAULT 'dojo' — у существующих строк и у вставок без явной лестницы.
-- points у 'elo' — рейтинг Эло на понедельник 00:00 UTC.
ALTER TABLE core.ladder_snapshots
    ADD COLUMN ladder TEXT NOT NULL DEFAULT 'dojo' CHECK (ladder IN ('dojo', 'elo'));
ALTER TABLE core.ladder_snapshots DROP CONSTRAINT ladder_snapshots_pkey;
ALTER TABLE core.ladder_snapshots ADD PRIMARY KEY (ladder, week_start, user_id);
