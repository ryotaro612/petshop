# Requirements: sprite-sheet projects

Status: draft, elicited on 2026-12-03. Items marked **Open** still need a decision.

## Goal

Turn one anime illustration into one sprite sheet for a desktop pet (an app like Codex Pet that notifies the user when an AI agent's turn ends), through a guided project that keeps every intermediate artifact so the user can compare, reuse and redo steps.

The pet app accepts any frame count and cell size, and shows the character over any desktop background. Characters come from different artists, so sheets of the same character need not match each other.

## Navigation

- **N1** The sidebar has two items: **Projects** and **Balance** (the Runpod balance). Projects has no submenu; the History page is removed.
- **N2** The Projects item opens the **projects page**: one tile per project, sorted by last update (newest first), a search box that filters by project name, and a **plus** button that creates a project. No groups, tags or folders. Expect tens to hundreds of projects.
- **N3** Each tile shows the project name and a preview: the video selected in step 3, or else the image selected in step 2. The video is a still until it plays: while the pointer is over the tile, or from "Play video" in the tile's menu, which keeps it playing until "Pause video" and is the way to play it on a phone; the menu plays one tile's video at a time. Sheets are not stored (S4.8), so they are not previewed.
- **N4** Clicking a tile opens the project at its furthest step.
- **N5** A project can be deleted from the projects page, with a confirmation, because deletion removes all of its artifacts.
- **N6** Inside a project, a step indicator shows the four steps; the user can go back to any completed step. Changing an earlier step keeps all later artifacts.

## Project steps

### Step 1: Name

- **S1.1** The user names the project; the name is shown on its tile and can be renamed later.

### Step 2: Image

Steps 2 and 3 were merged on 2026-12-05: one page takes an upload, edits it optionally, and stores it.

- **S2.1** The user uploads a PNG, JPEG or WebP image (up to 20 MB) and saves it to the project.
- **S2.2** Before saving, the user can make the image transparent: the app removes the background with rembg (locally). Optional.
- **S2.3** Before saving, the user can fill the transparent area with a solid chroma-key color, because the video model needs an opaque image and a known flat color can be removed exactly from the frames later. Optional, and independent of S2.2, so an upload that is already transparent can be filled directly. The app chooses the key color automatically, as a color far from every color in the character, and shows it.
- **S2.4** The user sees the result of the chosen edits before saving, because a flaw here is repeated in every paid video.
- **S2.5** The image keeps its original framing (no cropping to the character).
- **S2.6** Saving stores only the result of the chosen edits, not the original upload. Until then the app keeps the upload and the result of each combination of edits tried (at most four), so switching back is instant and a restart loses nothing; choosing another file, removing it, or saving deletes them, so the same result is not saved twice.
- **S2.7** The page lists the project's stored images with previews; the user can download any of them from its tile's menu, delete any of them except one that step 3 generated videos from (S3.4), and selects one as the input for step 3. Images belong to one project and are deleted with it.

### Step 3: Video

- **S3.1** The user writes a prompt and a negative prompt, chooses the resolution (480p, 720p or 1080p; 720p by default), and generates a 3-second video from the image selected in step 2 with WAN 2.5, with the safety checker off. The form does not show a cost estimate; the balance page shows what was spent.
- **S3.2** A request is sent only when the user presses Generate, because each request is billed.
- **S3.3** Expect about ten videos per project before one is good. The page lists the project's videos with their prompts so the user can play and compare them, and copy an earlier prompt, while writing the next one; the user can delete videos and select one for step 4.
- **S3.4** Every video records the image it was generated from and shows it as a thumbnail on its tile, so the user can tell which image a prompt was tried on. Videos made from an earlier image stay listed after the selection changes; step 2 refuses to delete an image that videos were generated from, since they cost money to make again.
- **S3.5** The image reaches Runpod as a time-limited presigned R2 URL, made by the app. The app records each file it puts in R2 and removes it once its job has finished or its URL has expired, since a job that is still running may not have downloaded it yet.
- **S3.6** The app picks a random seed for each request and records it; each video shows its seed, so the user can enter an earlier video's seed in the form, to vary the prompt while keeping a similar motion. Runpod's response does not report the seed, so the app must send it.
- **S3.7** Generation runs in the background with visible progress; the user can keep working or leave the page, and the app collects the result after a restart.
- **S3.8** No per-project cost total for now.

### Step 4: Sprite sheet

Redesigned on 2026-12-06: every frame is cut out up front, so choosing a range is instant and each preview shows the real result. Changed on 2026-12-07: the frames are cut out with ffmpeg's chroma key instead of rembg, because the user found the result better on a real WAN 2.5 video, and it is far faster: 73 frames (1098x838) took about 2 s, where rembg took about 5.5 s per frame, 6 min 40 s in all, on a 780x1182 video.

- **S4.1** The app takes every frame of the video selected in step 3 at the video's own frame rate (24 fps for WAN 2.5); frames are neither dropped nor interpolated.
- **S4.2** Opening the step starts cutting the character out of every frame, in the background, with visible progress, by making the chroma key background of S2.3 transparent with ffmpeg (its `chromakey` filter). The key color is read from the edge of the video's first frame, not taken from the fill, because the video model shifts it (a #00FF00 fill came back as #1DE61C). A video whose background is not a flat, saturated color fails with a message that names S2.3's fill; there is no rembg fallback. The user can leave the page, and the app resumes after a restart. Only the selected video is processed. Since 2026-12-07 the cut-out frames are not stored in the database, where one 3-second video's frames took about 42 MB: their PNG files are a cache in the system's temporary folder (`petshop-frames`), and the database keeps only each frame's character box, written in one transaction once every frame is cut out, so the progress shown is indeterminate. When any of a video's files is gone, opening the step makes the frames again, which takes seconds.
- **S4.3** Soft edges (hair, anti-aliasing) are kept semi-transparent, and the key's tint is taken off the character's outline, where the video's compression smears the key into opaque pixels: each pixel loses its share of the key color and becomes transparent by as much (ffmpeg's `geq` filter, for a key of any color). Changed on 2026-12-07 from ffmpeg's `despill`, which knows only green and blue keys and left a blue line around a character on a cyan key. The character's own colors that lean toward the key, such as green clothes on a green key, turn partly transparent.
- **S4.4** The user chooses the first and the last frame with a two-handle slider; neither handle passes the other. There is no per-frame editing: a bad frame is avoided by changing the range or generating another video.
- **S4.5** The page previews the loop, large: an animation that repeats the chosen frames, over a checkerboard background, updating as the range changes. It starts at the video's frame rate; since 2026-12-07 the user can change the rate (1 to 60 frames per second) to see the loop as the pet app will play it. The rate changes only the preview: the sheet is a PNG and holds no rate (S4.8). It is the only preview: whether the last frame flows into the first shows as it repeats, and neither the two end frames nor the sheet image are shown.
- **S4.6** The cell size is the smallest rectangle that contains the character in every frame of the range, plus a margin of a few pixels so soft edges are not clipped. The frame count is the range's length; with "Ping-pong loop" ticked, the sheet holds the range forward and then backward without repeating the two end frames (2n − 2 cells for n frames), so a player that only plays a sheet's cells in order loops without a jump, and the preview plays the same cells. Frames keep the video's resolution; no scale option for now.
- **S4.7** Frames are laid out in a grid as close to square as possible, left to right and top to bottom. The page shows the sheet's numbers next to Download: the frame count, the cell size, the columns and rows, and the sheet's size.
- **S4.8** The user downloads the sheet as a PNG only (no metadata file). Sheets are not stored or listed: a sheet is rebuilt from the cut-out frames and a range whenever it is wanted.

Not built yet, deferred on 2026-12-06:

- **S4.9** Suggested ranges: the app suggests frame ranges whose end flows back into the start, ranked by both appearance and motion (the frames around the seam must move the same way, not only look alike).
- **S4.10** Drift correction, on by default and switchable per sheet: it keeps the character's centroid and size fixed by removing the slow trend (a moving average of about one second) while the character's own motion stays, with the ends of the range aligned so the loop does not jump. A general video stabilizer does not fit, because with a flat background it can only track the character and would remove its motion.

## Constraints

- **C1** Every artifact that costs money or minutes to make (image, video, cut-out frames) and its inputs (prompt, negative prompt, resolution, seed, cost, Runpod job id) is stored, so a step can be redone without repeating paid requests.
- **C2** Image and video generation runs on Runpod Public Endpoints; rembg and image processing run locally, in the background with visible progress.
- **C3** Videos are kept by the app, because Runpod's result URLs expire after 7 days.
- **C4** Deleting a project deletes all of its artifacts (cascading foreign keys).
- **C5** Frames are taken from MP4 with the `ffmpeg` command, run as an external command like rembg (which only step 2 uses), because Go cannot decode MP4 and no pure-Go decoder is mature; Go wrappers such as ffmpeg-go or go-astiav still need ffmpeg itself.
