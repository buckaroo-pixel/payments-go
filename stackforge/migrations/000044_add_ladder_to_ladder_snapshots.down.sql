DELETE FROM core.ladder_snapshots WHERE ladder <> 'dojo';
ALTER TABLE core.ladder_snapshots DROP CONSTRAINT ladder_snapshots_pkey;
ALTER TABLE core.ladder_snapshots DROP COLUMN ladder;
ALTER TABLE core.ladder_snapshots ADD PRIMARY KEY (week_start, user_id);
