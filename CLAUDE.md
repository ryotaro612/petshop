# Instructions for Claude

Read `AGENTS.md` first and follow it. This project is one Go web application (Go renders the pages, Datastar drives the browser) that delegates image and video generation to RunPod Public Endpoints.

Preserve the product requirements in `README.md`: whole-image prompt editing, masked local edits with outside-mask preservation, image-to-video, loop preview, and a 56-frame sprite sheet with 780x780 cells. Do not assume local GPU inference. Do not expose credentials or send paid RunPod requests without an explicit user request.

Read `MEMORY.md` for the conversation-derived product requirements and architecture choices. Keep it current when durable decisions change.
