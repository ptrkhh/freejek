import adapter from "@sveltejs/adapter-static";
import { sveltekit } from "@sveltejs/kit/vite";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [
    sveltekit({
      // A single-page app: the Go server (and Tauri) serve index.html for every path that isn't a file.
      adapter: adapter({ fallback: "index.html" }),
      // Deploys are noticed when the tab regains focus; polling would cost riders data on 3G.
      version: { pollInterval: 0 },
    }),
  ],
  // Tauri expects a fixed port and shows Rust errors in the same terminal.
  clearScreen: false,
  server: {
    port: 1420,
    strictPort: true,
    proxy: { "/api": "http://127.0.0.1:8090" },
    watch: { ignored: ["**/src-tauri/**", "**/server/**"] },
  },
});
