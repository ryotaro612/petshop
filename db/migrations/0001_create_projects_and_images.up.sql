-- Comments sit inside CREATE TABLE, where sqlite_schema keeps them; SQLite has no COMMENT ON.
CREATE TABLE projects (
	-- A guided run from one illustration to one sprite sheet, shown as a tile.

	-- UUIDv7 text; time-ordered, so new rows append to the primary-key index.
	project_id        TEXT PRIMARY KEY,
	-- Name the user gives in step 1; shown on the tile and searched by.
	name              TEXT NOT NULL,
	-- Image chosen in step 2 as the input of step 3; NULL until the user selects one.
	selected_image_id TEXT REFERENCES images (image_id) ON DELETE SET NULL,
	-- Creation time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at        TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	-- Last change to the project or its artifacts, in UTC; tiles sort by it.
	updated_at        TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE images (
	-- An image stored in step 2 of a project: an upload with the chosen edits applied.

	-- UUIDv7 text; time-ordered, so new rows append to the primary-key index.
	image_id   TEXT PRIMARY KEY,
	-- Project the image belongs to; deleting the project deletes its images.
	project_id TEXT NOT NULL REFERENCES projects (project_id) ON DELETE CASCADE,
	-- File name as uploaded, shown as the image's text alternative.
	name       TEXT NOT NULL,
	-- PNG, JPEG or WebP bytes; the content type is detected from them when served.
	data       BLOB NOT NULL,
	-- Save time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Lists a project's images, newest first, in step 2 (illustration.Store.list).
CREATE INDEX images_project_id_created_at ON images (project_id, created_at);
