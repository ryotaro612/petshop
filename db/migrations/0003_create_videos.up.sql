-- Adds step 3: video requests made from a project's images, each provider
-- model's own inputs and responses, how each request finished, the videos
-- that came back, the video selected for step 4, and the images lent to
-- Runpod through R2. Each rule is a key: constant columns such as
-- wan25_jobs.model and videos.succeeded let a foreign key carry it.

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
	-- Images put in the R2 bucket for Runpod to download (S3.5); each is removed from the bucket once its job has left the queue.

	-- The object's key in the bucket.
	object_key   TEXT PRIMARY KEY,
	-- The request it was put for. Not a foreign key: the file is put before Runpod accepts the job, so before the request
	-- is stored, and a cascade from a deleted project would forget a file still in the bucket; the worker removes files
	-- whose request is gone instead.
	video_job_id TEXT NOT NULL,
	-- Upload time in UTC (YYYY-MM-DD HH:MM:SS); a file whose request was never stored is removed once its URL has expired.
	created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
