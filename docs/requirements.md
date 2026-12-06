# Requirements: sprite-sheet projects

Status: draft, elicited on 2026-12-03. Items marked **Open** still need a decision.

## Goal

Turn one anime illustration into one sprite sheet for a desktop pet (an app like Codex Pet that notifies the user when an AI agent's turn ends), through a guided project that keeps every intermediate artifact so the user can compare, reuse and redo steps.

The pet app accepts any frame count and cell size, and shows the character over any desktop background. Characters come from different artists, so sheets of the same character need not match each other.

## Navigation

- **N1** The sidebar has two items: **Projects** and **Balance** (the Runpod balance). Projects has no submenu; the History page is removed.
- **N2** The Projects item opens the **projects page**: one tile per project, sorted by last update (newest first), a search box that filters by project name, and a **plus** button that creates a project. No groups, tags or folders. Expect tens to hundreds of projects.
- **N3** Each tile shows the project name and a preview of the furthest step's newest artifact: the newest sheet, else the newest video, else the image. Redoing an earlier step does not change it.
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
- **S2.7** The page lists the project's stored images with previews; the user can delete any of them except one that step 3 generated videos from (S3.4), and selects one as the input for step 3. Images belong to one project and are deleted with it.

### Step 3: Video

- **S3.1** The user writes a prompt and a negative prompt, chooses the resolution (480p, 720p or 1080p; 720p by default), and generates a 3-second video from the image selected in step 2 with WAN 2.5, with the safety checker off. The form does not show a cost estimate; the balance page shows what was spent.
- **S3.2** A request is sent only when the user presses Generate, because each request is billed.
- **S3.3** Expect about ten videos per project before one is good. The page lists the project's videos with their prompts so the user can play and compare them, and copy an earlier prompt, while writing the next one; the user can delete videos and select one for step 4.
- **S3.4** Every video records the image it was generated from and shows it as a thumbnail on its tile, so the user can tell which image a prompt was tried on. Videos made from an earlier image stay listed after the selection changes; step 2 refuses to delete an image that videos were generated from, since they cost money to make again.
- **S3.5** The image reaches Runpod as a time-limited presigned R2 URL, made by the app. The app records each file it puts in R2 and removes it once its job has left the queue, since Runpod has downloaded it by then.
- **S3.6** The app picks a random seed for each request and records it; each video shows its seed, so the user can enter an earlier video's seed in the form, to vary the prompt while keeping a similar motion. Runpod's response does not report the seed, so the app must send it.
- **S3.7** Generation runs in the background with visible progress; the user can keep working or leave the page, and the app collects the result after a restart.
- **S3.8** No per-project cost total for now.

### Step 4: Sprite sheet

The step runs in this order, so the slow background removal only touches the chosen range:

- **S4.1** The app takes every frame of the selected video at the video's own frame rate (24 fps for WAN 2.5); frames are neither dropped nor interpolated.
- **S4.2** The app cuts the character out roughly by the key color (fast), measures drift, and suggests frame ranges whose end flows back into the start, ranked by both appearance and motion (the frames around the seam must move the same way, not only look alike). The user picks a suggestion or chooses the first and last frame by hand, and previews the loop. Most sheets loop seamlessly; a few, by the user's taste, do not. There is no per-frame editing: a bad frame is avoided by changing the range or generating another video.
- **S4.3** Drift correction is on by default and can be turned off per sheet, with both previewable. It keeps the character's centroid (the mean position of its pixels) and size fixed: the slow trend (a moving average of about one second) is removed, while the character's own motion stays. The ends of the range are aligned so the loop does not jump. A general video stabilizer does not fit, because with a flat background it can only track the character and would remove its motion.
- **S4.4** Only the frames in the range go through rembg, with **soft edges**: semi-transparent pixels (hair, anti-aliasing) are kept, and the key color mixed into them is removed exactly, since the key color is known (measured again from each frame's border, as compression shifts it). The cut-out frames are stored, so another sheet from the same video does not wait for rembg again.
- **S4.5** The cell size is the smallest rectangle that contains the character in every frame of the range, plus a margin of a few pixels so soft edges are not clipped. The frame count is the range's length.
- **S4.6** Frames are laid out in a grid as close to square as possible, left to right and top to bottom. The page shows the cell size, the frame count, and the number of columns and rows.
- **S4.7** Before downloading, the user previews the loop over white, black and checkerboard backgrounds.
- **S4.8** The user downloads the sheet as a PNG only (no metadata file). Sheets made earlier in the project are listed and can be downloaded or deleted. Each sheet's recipe (video, range, cell size, drift correction) is recorded in the database but not shown.

## Constraints

- **C1** Every artifact (image, video, cut-out frames, sheet) and its inputs (prompt, negative prompt, resolution, seed, cost, Runpod job id) is stored, so a step can be redone without repeating paid requests.
- **C2** Image and video generation runs on Runpod Public Endpoints; rembg and image processing run locally, in the background with visible progress.
- **C3** Videos are kept by the app, because Runpod's result URLs expire after 7 days.
- **C4** Deleting a project deletes all of its artifacts (cascading foreign keys).
- **C5** Frames are taken from MP4 with the `ffmpeg` command, run as an external command like rembg, because Go cannot decode MP4 and no pure-Go decoder is mature; Go wrappers such as ffmpeg-go or go-astiav still need ffmpeg itself.
