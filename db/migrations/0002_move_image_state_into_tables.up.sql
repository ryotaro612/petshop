-- Moves the selected image from the nullable projects.selected_image_id into
-- selected_images, and adds the tables that keep step 2's upload and its
-- previews, which were in memory.
--
-- SQLite cannot drop a column with a foreign key, so projects is rebuilt. With
-- foreign keys on (db.Open), dropping projects would delete every image, so
-- images is rebuilt too and the old tables are dropped child first: dropping
-- the old images only clears selected_image_id, already copied, and dropping
-- the old projects then has no images left to delete. Renaming a table updates
-- the foreign keys that point at it.

CREATE TABLE selections_0002 AS
	SELECT project_id, selected_image_id AS image_id FROM projects WHERE selected_image_id IS NOT NULL;

CREATE TABLE projects_0002 (
	-- A guided run from one illustration to one sprite sheet, shown as a tile.

	-- UUIDv7 text; time-ordered, so new rows append to the primary-key index.
	project_id TEXT PRIMARY KEY,
	-- Name the user gives in step 1; shown on the tile and searched by.
	name       TEXT NOT NULL,
	-- Creation time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	-- Last change to the project or its artifacts, in UTC; tiles sort by it.
	updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO projects_0002 (project_id, name, created_at, updated_at)
	SELECT project_id, name, created_at, updated_at FROM projects;

CREATE TABLE images_0002 (
	-- An image saved in step 2 of a project: an upload with the chosen edits applied.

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
-- Lets selected_images point at an image of the same project.
CREATE UNIQUE INDEX images_project_id_image_id ON images (project_id, image_id);

CREATE TABLE selected_images (
	-- The image a project uses as step 3's input; no row until the user selects one.

	-- One selection per project.
	project_id TEXT PRIMARY KEY REFERENCES projects (project_id) ON DELETE CASCADE,
	-- The selected image, in the same project; deleting it clears the selection.
	image_id   TEXT NOT NULL,
	FOREIGN KEY (project_id, image_id) REFERENCES images (project_id, image_id) ON DELETE CASCADE
);
INSERT INTO selected_images (project_id, image_id) SELECT project_id, image_id FROM selections_0002;
DROP TABLE selections_0002;

CREATE TABLE image_uploads (
	-- The file chosen in step 2's uploader, kept while its edits are previewed; one per project.

	-- The project; a new upload replaces the old one and its drafts.
	project_id TEXT PRIMARY KEY REFERENCES projects (project_id) ON DELETE CASCADE,
	-- File name as uploaded.
	name       TEXT NOT NULL,
	-- PNG, JPEG or WebP bytes as uploaded.
	data       BLOB NOT NULL,
	-- Upload time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE image_drafts (
	-- One combination of edits applied to the project's upload, kept so switching back to it is instant.

	-- UUIDv7 text; time-ordered, so the newest draft has the largest id.
	image_draft_id TEXT PRIMARY KEY,
	-- The upload it was made from; replacing or removing the upload deletes its drafts.
	project_id     TEXT NOT NULL REFERENCES image_uploads (project_id) ON DELETE CASCADE,
	-- 1 when rembg removed the background.
	transparent    INTEGER NOT NULL CHECK (transparent IN (0, 1)),
	-- "#RRGGBB" the transparent area was filled with; NULL when it was not filled.
	key_color      TEXT CHECK (key_color GLOB '#[0-9A-F][0-9A-F][0-9A-F][0-9A-F][0-9A-F][0-9A-F]'),
	-- PNG, JPEG or WebP bytes after the edits.
	data           BLOB NOT NULL
);

-- At most one draft per combination of edits, so at most four per project;
-- also finds the draft for the ticked edits (illustration.Store.draftFor).
CREATE UNIQUE INDEX image_drafts_project_id_edits
	ON image_drafts (project_id, transparent, key_color IS NOT NULL);
