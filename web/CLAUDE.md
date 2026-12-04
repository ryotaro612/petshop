# web

- Import each Carbon element's own file, as the Carbon docs show (`…/dropdown/dropdown.js`), not a folder's `index.js`, which registers extra elements.
- Keep one stylesheet per page in `web/` (`sessions.css`, `balance.css`, …) and only the shell shared by every page in `app.css`, so no file grows long. make copies and the binary embeds every `web/*.css`; link a page's file from the top of its body with `@layout.Stylesheet("name.css")`, not from the layout's `<head>`: the body sits in `#main`, which Datastar replaces on navigation, so the stylesheet applies only while its page is shown.
