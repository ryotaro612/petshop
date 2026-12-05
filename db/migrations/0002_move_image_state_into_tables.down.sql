-- Puts the selection back into projects.selected_image_id, rebuilding projects
-- and images child first as the up migration does, and drops the tables that
-- kept step 2's upload and previews; those were in memory before.

DROP TABLE image_drafts;
DROP TABLE image_uploads;

CREATE TABLE selections_0002 AS SELECT project_id, image_id FROM selected_images;
DROP TABLE selected_images;

CREATE TABLE projects_0002 (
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
INSERT INTO projects_0002 (project_id, name, created_at, updated_at)
	SELECT project_id, name, created_at, updated_at FROM projects;

CREATE TABLE images_0002 (
	-- An image stored in step 2 of a project: an upload with the chosen edits applied.

	-- UUIDv7 text; time-ordered, so new rows append to the primary-key index.
	image_id   TEXT PRIMARY KEY,
	-- Project the image belongs to; deleting the project deletes its images.
	project_id TEXT NOT NULL REFERENCES projects_0002 (project_id) ON DELETE CASCADE,
	-- File name as uploaded, shown as the image's text alternative.
	name       TEXT NOT NULL,
	-- PNG, JPEG or WebP bytes; the content type is detected from them when served.
	data       BLOB NOT NULL,
	-- Save time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO images_0002 (image_id, project_id, name, data, created_at)
	SELECT image_id, project_id, name, data, created_at FROM images;

DROP TABLE images;
DROP TABLE projects;
ALTER TABLE projects_0002 RENAME TO projects;
ALTER TABLE images_0002 RENAME TO images;

-- Lists a project's images, newest first, in step 2 (illustration.Store.list).
CREATE INDEX images_project_id_created_at ON images (project_id, created_at);

-- Set after the renames, so the old images table's drop cannot clear it.
UPDATE projects SET selected_image_id = (
	SELECT image_id FROM selections_0002 WHERE selections_0002.project_id = projects.project_id);
DROP TABLE selections_0002;
