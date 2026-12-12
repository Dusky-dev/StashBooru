-- Artist inheritance walks studios by parent_id. Migration 9 created this
-- index, but a later studios table rebuild dropped it, so SQLite built a
-- temporary one for every inherited-Tag filter and count.
CREATE INDEX IF NOT EXISTS index_studios_on_parent_id ON studios (parent_id);
