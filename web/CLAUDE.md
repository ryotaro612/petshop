# web

- Import each Carbon element's own file, as the Carbon docs show (`…/dropdown/dropdown.js`), not a folder's `index.js`, which registers extra elements.
- Keep one stylesheet per page in `web/` (`sessions.css`, `balance.css`, …) and only the shell shared by every page in `app.css`, so no file grows long. make copies and the binary embeds every `web/*.css`; link a new file from the layout's `<head>` (`layout/layout.templ`), not from its page, because later pages arrive as Datastar patches of `#main`.
