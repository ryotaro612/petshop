# Agent instructions

## Project intent
Build a local-first illustration editing and sprite production tool. One Go web application is both the backend and the frontend: Go renders the HTML and holds the domain logic, and Datastar drives the browser side over SSE. Image and video generation is delegated to RunPod Public Endpoints. The user prioritizes visual quality and iterative prompt edits.

## Requirements
- Support both whole-image prompt edits and mask-scoped edits.
- Preserve pixels outside a partial-edit mask by compositing the generated result over the original with the mask, in Go.
- Support image-to-video generation and later video-to-sprite-sheet processing.
- Target a loopable 56-frame sheet with 780x780 pixels per frame; allow preview and loop adjustment before packing.
- Keep the local Mac free of heavyweight model inference; do not assume a local GPU.
- Keep the RunPod API key out of browser code, templates, README examples, and git. Read it from the environment (`RUNPOD_API_KEY`) on the server only.
- Do not silently incur RunPod charges. Public Endpoints bill per request; do not send generation requests on the user's behalf without being asked.

## Implementation
- Go + Datastar (`github.com/starfederation/datastar-go`); pages are templ components (`app/*.templ`). Node.js is used only at build time: `web/` bundles the Carbon Web Components with Vite into `tmp/carbon.js`, which the binary embeds. Do not add Python tooling or a Node.js runtime dependency.
- Keep model-specific request details configurable; do not claim a model supports masks, end frames, or pose control until verified against the endpoint's docs.
- Prefer clear stages: input validation/upload, job submission, result retrieval, local post-processing, preview/export.
- Video-to-sprite-sheet conversion may run in Go or on RunPod; decide when it is implemented.
- Document any temporary limitation in README.
- Do not commit images, videos, masks, model weights, or `.env`.

## Conversation continuity
- Read `MEMORY.md` at the start of work. It records durable requirements and decisions from earlier discussion so the user does not need to repeat them.
- If the user gives a durable new preference or changes a project decision, update `MEMORY.md` and the relevant implementation docs.
