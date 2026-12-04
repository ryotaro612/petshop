# web

- Import each Carbon element's own file, as the Carbon docs show (`…/dropdown/dropdown.js`), not a folder's `index.js`, which registers extra elements.
- Keep one stylesheet per page (`projects.css`, `balance.css`, …) and only the shell shared by every page in `app.css`, so no file grows long.
