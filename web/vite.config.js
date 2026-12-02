import { defineConfig } from "vite";

// Used only at build time: `make build` bundles src/carbon.js into ../app/static/carbon.js.
export default defineConfig({
  build: {
    lib: { entry: "src/carbon.js", formats: ["es"], fileName: () => "carbon.js" },
    outDir: "../app/static",
    emptyOutDir: false,
    minify: true,
  },
});
