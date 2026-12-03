-- image_id, not id: a descriptive key name keeps joins readable (SQL Antipatterns, "ID Required").
-- The file itself lives in the row, not as a path to a file elsewhere ("Phantom Files").
CREATE TABLE images (
	image_id   TEXT PRIMARY KEY,
	name       TEXT NOT NULL,
	data       BLOB NOT NULL,
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
