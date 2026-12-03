# layout

- Prefer Datastar over templ for behavior: templ only renders HTML. The layout is sent once; sidebar navigation requests the same path with Datastar, and `Serve` answers a Datastar request with only `#title` and `#main` (`Content`), and a page load with the whole `Page`, so the shell and component state survive.
