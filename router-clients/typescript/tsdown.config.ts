import { defineConfig } from "tsdown";

export default defineConfig({
  entry: "src/index.ts",
  // The client runs anywhere with fetch: Node, Deno, Bun and browsers.
  platform: "neutral",
  dts: true,
  // Keeps package.json's exports pointed at the built files.
  exports: true,
});
