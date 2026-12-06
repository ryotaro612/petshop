-- Adds step 4: the frames of a selected video with the character cut out,
-- which take minutes to make and are kept so any range of them can be laid
-- out as a sprite sheet. Sheets themselves are not stored (S4.8).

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
