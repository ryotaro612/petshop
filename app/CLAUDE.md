# app

- Prefer Datastar over templ for behavior: templ only renders HTML. The layout is sent once; sidebar navigation requests the same path with Datastar, and page handlers answer a `Datastar-Request` with only `#title` and `#main`, so the shell and component state survive.
