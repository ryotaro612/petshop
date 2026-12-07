# migrations

Design every table by *SQL Antipatterns* (Bill Karwin). The rules below are the ones that apply to this schema; the chapter name is in parentheses.

- Comment each table and column inside `CREATE TABLE` with at most two lines, preferably one.
- Never edit a migration that has been committed or applied; add a new numbered `up` and `down` pair, because databases that already ran the old file will not run it again. The user merged `0001` to `0004` into `0001_create_schema` once, on 2026-12-06, and set `schema_migrations.version` to 1 in the only database; that was their decision, not a precedent. On 2026-12-07 they allowed it once more, to rewrite step 4's tables in `0001` when the frames' files moved out of the database; the frame tables of the existing databases were rebuilt by hand.
- Name a primary key after its table (`image_id`, not `id`), so joins and foreign keys read clearly (ID Required).
- Generate keys in Go as UUIDv7 text, because SQLite has no UUID type and version 7's time order appends new rows to the primary-key index.
- Declare a `FOREIGN KEY` for every reference to another table (Keyless Entry). SQLite enforces them only when each connection sets `PRAGMA foreign_keys = ON`, which `db.Open` does in its DSN; so a migration that drops a referenced table deletes or blocks its referencing rows.
- Rebuild a table to drop a column with a foreign key, which SQLite's `DROP COLUMN` refuses: golang-migrate runs each migration in a transaction, where foreign keys cannot be turned off, so copy the table and its children into new tables, drop the old ones child first, and rename the new ones, which updates the foreign keys that point at them (the former `0002`: `git show 9bc8078:db/migrations/0002_move_image_state_into_tables.up.sql`). Test both directions on a copy of `dev.sqlite` with `sqlite3`, since `make dev` applies a new migration to the real file as soon as it is saved.
- Do not use triggers. Express a rule with keys: a table whose primary key allows one row (`selected_videos`, `finished_video_jobs`), or a constant column a composite foreign key can carry (`wan25_jobs.model`, `videos.succeeded`).
- Store one value per column: no comma-separated lists (Jaywalking) and no numbered columns such as `tag1`, `tag2` (Multicolumn Attributes); use a dependent table instead.
- Give each attribute its own typed column instead of generic attribute-name and value rows (Entity-Attribute-Value).
- Point a foreign key at exactly one table; do not store a table name next to an id (Polymorphic Associations).
- Keep one table per kind of thing, not one per date or user (Metadata Tribbles).
- Store money as an integer of the smallest unit (for example micro-dollars for Runpod prices), not `REAL` (Rounding Errors).
- Put a fixed set of allowed values in a lookup table referenced by a foreign key, not in a `CHECK (x IN (…))` list (31 Flavors). Exception: a value only one provider's model takes, such as WAN 2.5's resolutions, is a `CHECK` in that model's table (`wan25_jobs`), since no other table shares it.
- Keep `video_jobs` and `videos` free of provider fields; a model's inputs, Runpod's job id and its raw answers, which carry the cost, go in the model's own table (`wan25_jobs`), so another provider adds a table instead of columns.
- Keep in `video_jobs` only what every model requires, such as the image a video starts from. An input only some models take, such as an end image, goes in the model's own table, though its foreign key to `images` is then written once per table.
- Store files such as images and videos in `BLOB` columns, not as paths to files elsewhere (Phantom Files). Step 4's cut-out frames are not such files: they are a cache outside the database that ffmpeg remakes from the stored video in seconds, and no column holds their paths.
- Make columns `NOT NULL` unless a missing value is meaningful; never use a sentinel such as `''` or `-1` for "unknown" (Fear of the Unknown).
- Add an index only for a query that needs it, and name the query in a comment (Index Shotgun).
- For tree-shaped data such as edit history, choose closure table or path enumeration over a bare `parent_id` when the tree must be queried by depth (Naive Trees).
