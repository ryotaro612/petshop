-- Comments sit inside CREATE TABLE, where sqlite_schema keeps them; SQLite has no COMMENT ON.
CREATE TABLE images (
	-- Images uploaded on the Video Generation page, the input of generated videos.

	-- UUIDv7 text; time-ordered, so new rows append to the primary-key index.
	image_id   TEXT PRIMARY KEY,
	-- File name as uploaded, shown to the user.
	name       TEXT NOT NULL,
	-- PNG, JPEG or WebP bytes; the content type is detected from them when served.
	data       BLOB NOT NULL,
	-- Upload time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
