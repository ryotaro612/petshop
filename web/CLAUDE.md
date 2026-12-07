# web

- Import each Carbon element's own file, as the Carbon docs show (`…/dropdown/dropdown.js`), not a folder's `index.js`, which registers extra elements.
- Keep one stylesheet per page (`projects.css`, `balance.css`, …) and only the shell shared by every page in `app.css`, so no file grows long.
- Do not patch Carbon or another package (`pnpm patch`) to fix its bug, because the user found a patched dependency hard to maintain; work around the bug in the app's own templates and styles, as the hand-made frame range slider does.
