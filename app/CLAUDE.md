# app

- Prefer Datastar over templ for behavior: templ only renders HTML. The layout is sent once; sidebar navigation requests the same path with Datastar, and page handlers answer a `Datastar-Request` with only `#title` and `#main`, so the shell and component state survive.
- Datastar patches replace the whole target element: send it back with all its attributes and classes, give components stable ids, and patch only the parts that change so components keep their own state.
