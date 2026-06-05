CREATE VIRTUAL TABLE wine_fts USING fts5(wine_id UNINDEXED, text);
