import { defineConfig } from "vite";

// Used only at build time: `make build` bundles src/carbon.js into
// ../app/static/carbon.js, and the theme it imports into ../app/static/carbon.css.
export default defineConfig({
  build: {
    lib: { entry: "src/carbon.js", formats: ["es"], fileName: () => "carbon.js", cssFileName: "carbon" },
    outDir: "../app/static",
    emptyOutDir: false,
    minify: true,
  },
});
