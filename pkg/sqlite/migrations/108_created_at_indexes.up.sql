-- Images and Videos are listed newest first by default. Without an index on
-- created_at, SQLite reads every row and sorts it for each page.
CREATE INDEX IF NOT EXISTS index_images_on_created_at ON images (created_at);
CREATE INDEX IF NOT EXISTS index_scenes_on_created_at ON scenes (created_at);
