import { defineConfig } from "tsdown";

export default defineConfig({
  entry: "src/index.ts",
  // The client runs anywhere with fetch: Node, Deno, Bun and browsers.
  platform: "neutral",
  dts: true,
  // Keeps package.json's exports pointed at the built files. legacy adds main
  // and types for tools that ignore exports, like TypeScript's node10 resolution.
  exports: { legacy: true },
});
