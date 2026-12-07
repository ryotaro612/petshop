# Agent instructions

## Project intent
Build a local-first tool that edits existing anime illustrations and turns them into videos and sprite sheets. One Go web application is both the backend and the frontend, with Datastar driving the browser. Image and video generation is delegated to RunPod Public Endpoints. The user prioritizes visual quality and iterative prompt edits.

## Requirements
- Support both whole-image prompt edits and mask-scoped edits.
- Preserve pixels outside a partial-edit mask by compositing the generated result over the original with the mask, in Go, because the Public Endpoint edit models do not take a mask and may redraw the whole image.
- Follow `docs/requirements.md` for the sprite-sheet project workflow; it records the user's decisions (frames at the video's own rate, cell size computed per sheet, loop range chosen by the user).
- Call one guided run from an illustration to a sprite sheet a *project*, not a session or workflow: "session" reads as a login session in a web app, and "workflow" or "pipeline" names the steps (and ComfyUI graphs), not one run of them.
- Keep generation off the local Mac; do not assume a local GPU.
- Serve the app from one binary; the only other programs it needs are rembg (step 2's background removal) and ffmpeg with its ffprobe (step 4's frames and their chroma key cut-out), run locally as external commands.
- Keep the RunPod API key out of browser code, templates, README examples, and git. Read it from the environment (`RUNPOD_API_KEY`) on the server only.
- Keep `make run` free of any secret manager: it reads the secrets from its environment, so a developer needs no `op`. The user keeps theirs in 1Password: `.env` holds only `op://` references and the ignored `run.local.sh` starts `make run` through `op run`. Never write a real key into `.env` or any other file.
- Do not send generation requests without being asked, because Public Endpoints bill per request. Try things with `make dev`, which is always faked and needs no `op run`; only `make run` with the bucket and every secret sends paid requests.
- The app fakes Runpod and R2 instead of exiting when the bucket or a secret is missing (the user's choice on 2026-12-08), so a production start that lost one saves sample videos in the production database; the startup warning is the only sign.
- Offer only video models whose safety checker can be turned off (`enable_safety_checker`) and that the user has tried with a real request; so far only WAN 2.5. A clip of 2 s or longer is fine, because clips are trimmed afterwards.

## Implementation
- Keep implementations minimal; mention an extra mechanism in one line instead of building it.
- Use values, not pointers, for our own types and receivers unless a pointer has a concrete advantage: a library requires it, the value holds a lock, or it must be shared, like the one `*http.Client` the app uses for every outgoing call.
- Return at most two values: report a missing row as a sentinel error rather than an extra `ok bool`, and group other results in a struct (`retouch.Result`).
- Keep SQL in a store, as in `project.Store`, not in handlers, so handlers deal only with requests and templates; the store logs its own failures with the logger `main` creates, so each failure is logged once.
- Name packages with one lowercase word and nest a part of a feature under it (`project/naming`) instead of a compound name such as `newproject`; pick names that do not stutter at the call site (`naming.NewCreateHandler`, not `naming.NewNamingHandler`), as Go's naming guidance says.
- Keep a step's frontend (handlers, templates, form reading, Datastar signals and messages) in its package, and its internal logic (rules, types, storage) in a subpackage named for what it provides, not for its layer, such as `project/illustration/gallery`, `project/video/studio` and `project/sheet/reel` rather than `store`; the frontend calls the subpackage's exported API.
- Build links to a project's step pages from `project/path.go` (`NewPath`, `NamePath`, `ImagePath`, `VideoPath`, `SheetPath`), not from literal strings, so each path is written once; the paths live in `project`, not in the step packages, because the step indicator in `project` links to every step and the step packages already import `project`.
- Name a file after the page or operation it serves (`list.go`, `search.go`, `delete.go`), and give its template and tests the same name (`delete.templ`, `delete_test.go`), so each handler's code and tests sit side by side.
- Node.js is allowed only at build time (Vite bundles Carbon into the binary). Do not add a Node.js runtime dependency or Python tooling other than rembg, which is installed with a plain venv, not uv.
- Use Carbon Web Components for the UI: it is maintained and has the controls an editor needs. Pico CSS and Spectrum CSS were rejected as archived, Chota as unmaintained.
- Take Datastar from its GitHub release, because the npm package's latest version is an old beta.
- Datastar patches replace the whole target element: send it back with all its attributes and classes, give components stable ids, and patch only the parts that change so components keep their own state.
- Answer Datastar requests through the Datastar Go SDK (`datastar.NewSSE`), not plain HTML, because later steps stream progress over one response. Only a full page load answers with plain HTML.
- Read form values and uploads before `datastar.NewSSE`, because it starts the response; `datastar.ReadSignals` reads signals only from a GET query or a JSON body, not from a form post.
- Once a response or job runs long (step 3's progress streams), derive request contexts from an app context with `http.Server`'s `BaseContext` and cancel it after the deadline; do not add this before something long-running exists.
- Link a page's stylesheet from the top of its body with `@layout.Stylesheet("name.css")`, not from the layout's `<head>`: the body sits in `#main`, which Datastar replaces on navigation, so the stylesheet applies only while its page is shown. Only the shared shell (`app.css`) goes in the head.
- Answer errors with `errorpage.Serve(w, r, status)`, not `http.Error` or `http.NotFound`, so the user sees the 4xx or 5xx page; it answers a Datastar request with status 200, because Datastar applies only successful responses.
- Answer 404 only when a store reports that the thing does not exist (`project.ErrNotFound`, or `errNotFound` in a step's store) and 500 for any other store error, as `project.Load` does, because a 404 page tells the user the thing was deleted.
- In the Makefile, write settings a user may override in upper case with `?=`, and internal names in lower case with `:=`, as the GNU Make manual recommends.
- Upload each image Runpod needs to Cloudflare R2 and give Runpod a presigned URL to it (`r2.Bucket.Upload`), because image-to-video endpoints take the image only as a URL, which a server on 127.0.0.1 cannot provide; the app's own copies stay in SQLite.
- Give a URL that the browser may keep for good (`Cache-Control: immutable`) a version that changes when its content is made again, as step 4's frame URLs do (`?v=`), because a browser kept showing the frames of an earlier extraction at the same URL.
- Give a flag a default only when production uses it: `-fake-video` has none, so an empty value means the real services and no code has to tell a default from a given value.
- Limit a repository-wide replacement to tracked files (`git ls-files`), because one once rewrote files under `.venv`.
- Document any temporary limitation in `README.local.md`.
- Do not commit images, videos, masks, model weights, or `.env`.

## Testing
- Follow *Unit Testing Principles, Practices, and Patterns* (Khorikov): test observable behavior through the public API, never private fields or unexported functions, so tests survive refactoring; private logic that needs its own tests is a missing abstraction to extract with a public API.
- Exception: a step's logic package may pin its schema rules (foreign keys, unique indexes, cascades) with SQL in `store_test.go` (`project/video/studio`), and read back what it stored, because those rules are easier to check there than through the routes.
- Write each test as Arrange, Act, Assert with one Act; split behaviors into separate tests or tables instead of branching on `if` inside a test.
- Follow the Go wiki's Go Test Comments: use `t.Error` so a test reports every failure, and `t.Fatal` only when setup fails or later checks cannot run; write messages as `Func(input) = got, want want`, naming the request for a handler (`GET /path = 404, want 200`).
- Fake only unmanaged out-of-process dependencies, which here means Runpod and the external commands: point the `runpod.Client` at an `httptest` server, as `TestMain` in `test/` does, so no test calls the real API, and replace rembg and ffmpeg with stand-ins, so tests run without them. Use the real SQLite for the app's own data, opened with `dbtest.Open(t)`.
- Put a setup helper that several packages' tests share in a `<package>/<package>test` subpackage, as `db/dbtest` and the standard library's `net/http/httptest` do, not in the package itself: it imports `testing`, and only tests import the subpackage, so the app binary never contains it. Do not write assert helpers.
- Test behavior that one handler or function decides with a unit test; add a browser test in `test/` only for what needs a real browser, such as Datastar patching the page or Carbon elements responding.
- Reproduce a reported browser problem in Google Chrome, the browser the user works in (Playwright's `Channel: "chrome"`), before fixing it: a fix made for WebKit's behavior once missed what the user saw.
- Name the value a test exercises `sut` (system under test), such as a handler, the mux, a client or an opened database; call a function under test directly.
- Call `t.Parallel()` at the start of every test and every `t.Run` subtest, and write table cases with a `name`.
- Pass `t.Context()` to code under test, not `context.Background()`, so its work is canceled when the test ends.
- Keep code under test free of process-wide state so it can run in parallel: use `flag.NewFlagSet`, take an `io.Writer` for output, and leave `slog.SetDefault`, `os.Exit` and environment reads to `main`. Pass values in as arguments instead of using `t.Setenv` or `t.Chdir`, which parallel tests cannot use.

## Conversation continuity
- Read `MEMORY.md` at the start of work. It records durable requirements and decisions from earlier discussion so the user does not need to repeat them.
- If the user gives a durable new preference or changes a project decision, update `MEMORY.md` and the relevant implementation docs.
