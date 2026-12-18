ALTER TABLE core.duels
    ADD COLUMN challenger_rating_before INT,
    ADD COLUMN challenger_rating_after INT,
    ADD COLUMN opponent_rating_before INT,
    ADD COLUMN opponent_rating_after INT;
