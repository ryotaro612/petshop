# app

- Prefer Datastar over templ for behavior: templ only renders HTML. The layout is sent once; sidebar navigation requests the same path with Datastar, and page handlers answer a `Datastar-Request` with only `#title` and `#main`, so the shell and component state survive.
- Answer errors with `serveError(w, r, status)`, not `http.Error` or `http.NotFound`, so the user sees the 4xx or 5xx page; it answers a Datastar request with status 200, because Datastar applies only successful responses.
