CREATE TABLE projects (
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

-- Copy instead of ALTER TABLE ... RENAME, so the stored schema carries the comments above.
INSERT INTO projects (project_id, name, created_at, updated_at)
SELECT session_id, name, created_at, updated_at FROM sessions;

DROP TABLE sessions;
