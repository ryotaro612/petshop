-- The whole schema. Comments sit inside CREATE TABLE, where sqlite_schema keeps them; SQLite has no COMMENT ON.
-- Each rule is a key: constant columns such as wan25_jobs.model and videos.succeeded let a foreign key carry it.

-- Steps 1 and 2: projects, their images, the selected image, and step 2's upload with its previews.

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

CREATE TABLE images (
	-- An image saved in step 2 of a project: an upload with the chosen edits applied.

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

-- Step 3: video requests made from a project's images, each provider model's own inputs and responses, how each
-- request finished, the videos that came back, the video selected for step 4, and the images lent to Runpod through R2.

CREATE TABLE video_models (
	-- The image-to-video models the app offers; a lookup table rather than a CHECK list.

	-- The model's id; for Runpod, the {model} in https://api.runpod.ai/v2/{model}/run.
	model TEXT PRIMARY KEY
);
INSERT INTO video_models (model) VALUES ('wan-2-5');

CREATE TABLE video_jobs (
	-- A video requested in step 3, whatever the model; it stays after the video arrives, so the video keeps its inputs (C1).
	-- Its model's table has a row for it too (wan25_jobs for wan-2-5). Keys cannot require that row, since each table
	-- would then need the other first, so video.Store.add writes both in one transaction.

	-- UUIDv7 text; time-ordered, so new rows append to the primary-key index.
	video_job_id TEXT PRIMARY KEY,
	-- Project the request belongs to; deleting the project deletes its requests.
	project_id   TEXT NOT NULL REFERENCES projects (project_id) ON DELETE CASCADE,
	-- The image it was generated from; the image cannot be deleted while a request uses it (S3.4).
	image_id     TEXT NOT NULL,
	-- The model asked; its own table (wan25_jobs for wan-2-5) holds the inputs and responses.
	model        TEXT NOT NULL REFERENCES video_models (model),
	-- Request time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	-- NO ACTION, checked at the end of the statement: deleting an image alone fails, while deleting the project removes both.
	FOREIGN KEY (project_id, image_id) REFERENCES images (project_id, image_id),
	-- Lets selected_videos point at a request of the same project; it also serves the list of a project's requests
	-- (video.Store.list), whose filter is its first column.
	UNIQUE (project_id, video_job_id),
	-- Lets a model's table point only at requests for that model.
	UNIQUE (video_job_id, model)
);

CREATE TABLE wan25_jobs (
	-- A WAN 2.5 request on Runpod: what it asked for and what Runpod answered; one table per model, since each takes and returns different fields.

	video_job_id    TEXT PRIMARY KEY,
	-- Always wan-2-5, so the foreign key below admits only wan-2-5 requests, and a request with a row here keeps its model.
	model           TEXT NOT NULL DEFAULT 'wan-2-5' CHECK (model = 'wan-2-5'),
	-- The prompts as sent; the form refuses an empty prompt.
	prompt          TEXT NOT NULL CHECK (prompt <> ''),
	negative_prompt TEXT NOT NULL,
	-- The resolutions WAN 2.5 offers; a CHECK list, since they belong to this model alone.
	resolution      TEXT NOT NULL CHECK (resolution IN ('480p', '720p', '1080p')),
	-- Length in seconds, within the 3 to 10 WAN 2.5 takes.
	duration        INTEGER NOT NULL CHECK (duration BETWEEN 3 AND 10),
	-- The seed the app chose or reused, a 32-bit non-negative integer; Runpod does not report it (S3.6).
	seed            INTEGER NOT NULL CHECK (seed BETWEEN 0 AND 2147483647),
	-- Runpod's job id, which the app polls until the job finishes; one row per job, so it is polled once.
	runpod_job_id   TEXT NOT NULL UNIQUE,
	-- Runpod's latest answer as raw JSON, as it sent it: /run's, then each /status; the final one has what
	-- Runpod billed in USD at output.cost.
	response        TEXT NOT NULL CHECK (json_valid(response)),
	FOREIGN KEY (video_job_id, model) REFERENCES video_jobs (video_job_id, model) ON DELETE CASCADE
);

CREATE TABLE finished_video_jobs (
	-- How a request ended: with a video or without one. One row at most, so a request cannot end both ways; a request
	-- runs until it has a row here. Why one failed is in the model's table: Runpod's answer in wan25_jobs, or none when
	-- Runpod forgot the job.

	video_job_id TEXT PRIMARY KEY REFERENCES video_jobs (video_job_id) ON DELETE CASCADE,
	-- 1 when a video came back, which videos then holds; 0 when the request failed.
	succeeded    INTEGER NOT NULL CHECK (succeeded IN (0, 1)),
	-- When the app learned how it ended, in UTC (YYYY-MM-DD HH:MM:SS).
	created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	-- Lets videos point only at a request that succeeded.
	UNIQUE (video_job_id, succeeded)
);

CREATE TABLE videos (
	-- A generated video, whatever the model that made it.

	-- The request it answers, whose id it shares and which names the model; deleting the request deletes the video.
	video_id  TEXT PRIMARY KEY,
	-- Always 1, so the foreign key below admits only a request that succeeded.
	succeeded INTEGER NOT NULL DEFAULT 1 CHECK (succeeded = 1),
	-- MP4 bytes as the model produced them.
	data      BLOB NOT NULL,
	FOREIGN KEY (video_id, succeeded) REFERENCES finished_video_jobs (video_job_id, succeeded) ON DELETE CASCADE
);

CREATE TABLE selected_videos (
	-- The video a project uses as step 4's input; no row until the user selects one.

	-- One selection per project.
	project_id TEXT PRIMARY KEY REFERENCES projects (project_id) ON DELETE CASCADE,
	-- A generated video of the same project; deleting it clears the selection.
	video_id   TEXT NOT NULL REFERENCES videos (video_id) ON DELETE CASCADE,
	FOREIGN KEY (project_id, video_id) REFERENCES video_jobs (project_id, video_job_id) ON DELETE CASCADE
);

CREATE TABLE r2_objects (
	-- Images put in the R2 bucket for Runpod to download (S3.5); each is removed from the bucket once its job has finished or its URL has expired.

	-- The object's key in the bucket.
	object_key   TEXT PRIMARY KEY,
	-- The request it was put for. Not a foreign key: the file is put before Runpod accepts the job, so before the request
	-- is stored, and a cascade from a deleted project would forget a file still in the bucket; the worker removes files
	-- whose request is gone instead.
	video_job_id TEXT NOT NULL,
	-- Upload time in UTC (YYYY-MM-DD HH:MM:SS); a file whose request was never stored is removed once its URL has expired.
	created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Step 4: the frames of a selected video with the character cut out, which take minutes to make and are kept so
-- any range of them can be laid out as a sprite sheet. Sheets themselves are not stored (S4.8).

CREATE TABLE frame_extractions (
	-- A video whose frames step 4 was asked to cut out, by opening the step with that video selected.

	-- The video; deleting it deletes its frames.
	video_id   TEXT PRIMARY KEY REFERENCES videos (video_id) ON DELETE CASCADE,
	-- Request time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE frame_sets (
	-- What ffmpeg found in the video, written once its frames are taken out; cutting them out fills video_frames
	-- until it has frame_count rows, which is when the extraction is done.

	video_id          TEXT PRIMARY KEY REFERENCES frame_extractions (video_id) ON DELETE CASCADE,
	-- How many frames the video has (S4.1).
	frame_count       INTEGER NOT NULL CHECK (frame_count > 0),
	-- The video's own frame rate, which the preview plays at.
	frames_per_second REAL NOT NULL CHECK (frames_per_second > 0),
	-- The frames' size in pixels.
	width             INTEGER NOT NULL CHECK (width > 0),
	height            INTEGER NOT NULL CHECK (height > 0)
);

CREATE TABLE video_frames (
	-- One frame of a video with the character cut out by rembg (S4.2, S4.3).

	video_id    TEXT NOT NULL REFERENCES frame_sets (video_id) ON DELETE CASCADE,
	-- Position in the video, from 0.
	frame_index INTEGER NOT NULL CHECK (frame_index >= 0),
	-- PNG bytes with a transparent background.
	data        BLOB NOT NULL,
	-- The smallest rectangle that holds the character's pixels, measured once here so a sheet's cell size
	-- (S4.6) needs no decoding: left and top inclusive, right and bottom exclusive; all 0 for an empty frame.
	box_left    INTEGER NOT NULL CHECK (box_left >= 0),
	box_top     INTEGER NOT NULL CHECK (box_top >= 0),
	box_right   INTEGER NOT NULL CHECK (box_right >= box_left),
	box_bottom  INTEGER NOT NULL CHECK (box_bottom >= box_top),
	PRIMARY KEY (video_id, frame_index)
);

CREATE TABLE failed_frame_extractions (
	-- An extraction that stopped: ffmpeg or rembg failed, as the app's log says. Trying again deletes the row.

	video_id   TEXT PRIMARY KEY REFERENCES frame_extractions (video_id) ON DELETE CASCADE,
	-- Failure time in UTC (YYYY-MM-DD HH:MM:SS).
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
