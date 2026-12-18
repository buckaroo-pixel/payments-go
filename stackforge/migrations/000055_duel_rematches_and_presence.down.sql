DROP TABLE core.duel_presence;
DROP INDEX core.duels_one_rematch_idx;
ALTER TABLE core.duels
    DROP COLUMN finish_reason,
    DROP COLUMN rematch_of_id;
