import { defineConfig } from "vite";

// Used only at build time: `make build` bundles src/carbon.js into ../tmp/carbon.js.
export default defineConfig({
  build: {
    lib: { entry: "src/carbon.js", formats: ["es"], fileName: () => "carbon.js" },
    outDir: "../tmp",
    emptyOutDir: false,
    minify: true,
  },
});
