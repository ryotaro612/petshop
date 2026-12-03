# Agent instructions

## Project intent
Build a local-first tool that edits existing anime illustrations and turns them into videos and sprite sheets. One Go web application is both the backend and the frontend, with Datastar driving the browser over SSE. Image and video generation is delegated to RunPod Public Endpoints. The user prioritizes visual quality and iterative prompt edits.

## Requirements
- Support both whole-image prompt edits and mask-scoped edits.
- Preserve pixels outside a partial-edit mask by compositing the generated result over the original with the mask, in Go, because the Public Endpoint edit models do not take a mask and may redraw the whole image.
- Support image-to-video generation and later video-to-sprite-sheet processing.
- Target a loopable 56-frame sheet with 780x780 pixels per frame; allow preview and loop adjustment before packing.
- Keep the local Mac free of model inference; do not assume a local GPU.
- Serve the whole app from one binary; nothing but the binary is needed to run it.
- Keep the RunPod API key out of browser code, templates, README examples, and git. Read it from the environment (`RUNPOD_API_KEY`) on the server only.
- Keep the key in 1Password: `.env` holds only an `op://` reference, and `make run` starts the app through `op run`, so 1Password must be unlocked to start it. Never write the real key into `.env`.
- Do not send generation requests without being asked, because Public Endpoints bill per request.
- Offer only video models whose safety checker can be turned off (`enable_safety_checker`) and that the user has tried with a real request; so far only WAN 2.5. A clip of 2 s or longer is fine, because clips are trimmed afterwards.

## Implementation
- Keep implementations minimal; mention an extra mechanism in one line instead of building it.
- Use values, not pointers, for our own types and receivers unless a pointer has a concrete advantage (a library requires it, or the value holds a lock); signal "not configured" with a zero field, not nil.
- Node.js is allowed only at build time (Vite bundles Carbon into the binary); do not add a Node.js runtime dependency or Python tooling.
- Use Carbon Web Components for the UI: it is maintained and has the controls an editor needs. Pico CSS and Spectrum CSS were rejected as archived, Chota as unmaintained.
- Import each Carbon element's own file, as the Carbon docs show (`…/dropdown/dropdown.js`), not a folder's `index.js`, which registers extra elements.
- Take Datastar from its GitHub release, because the npm package's latest version is an old beta.
- Prefer Datastar over templ for behavior: templ only renders HTML. The layout is sent once; sidebar navigation requests the same path with Datastar, and page handlers answer a `Datastar-Request` with only `#title` and `#main`, so the shell and component state survive.
- Datastar patches replace the whole target element: send it back with all its attributes and classes, give components stable ids, and patch only the parts that change so components keep their own state.
- Keep model-specific request details configurable; do not claim a model supports masks, end frames, or pose control until verified against the endpoint's docs.
- Prefer clear stages: input validation/upload, job submission, result retrieval, local post-processing, preview/export.
- Open: whether video-to-sprite-sheet conversion runs in Go or on RunPod.
- Open: how Runpod reads uploaded images. Most image-to-video endpoints take the image only as a URL, which a server on 127.0.0.1 cannot provide (Hailuo 2.3 Fast also takes base64). Uploads are stored in SQLite until this is decided.
- Document any temporary limitation in `README.local.md`.
- Do not commit images, videos, masks, model weights, or `.env`.

## Testing
- Put end-to-end tests in `test/`: they serve `app.NewMux` with an empty Runpod key and a temporary database, and drive it with Chromium through playwright-go. Run them with `make test`, which builds `app/static/` and installs Chromium first.
- Call `t.Parallel()` at the start of every test and every `t.Run` subtest, and write table cases with a `name`.
- Pass `t.Context()` to code under test, not `context.Background()`, so its work is canceled when the test ends.
- Keep code under test free of process-wide state so it can run in parallel: use `flag.NewFlagSet`, take an `io.Writer` for output, and leave `slog.SetDefault`, `os.Exit` and environment reads to `main`. Pass values in as arguments instead of using `t.Setenv` or `t.Chdir`, which parallel tests cannot use.

## Conversation continuity
- Read `MEMORY.md` at the start of work. It records durable requirements and decisions from earlier discussion so the user does not need to repeat them.
- If the user gives a durable new preference or changes a project decision, update `MEMORY.md` and the relevant implementation docs.
