import { writeFileSync } from "node:fs";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";

// keepDist re-creates dist/.gitkeep after every build: the Go binary embeds
// web/dist via go:embed, which needs one file present even on a fresh
// checkout that has not built the UI, and emptyOutDir would delete it.
function keepDist(): Plugin {
  return {
    name: "aemarket-keep-dist",
    closeBundle() {
      writeFileSync("dist/.gitkeep", "");
    },
  };
}

// The UI lives at / — where aeman mounts the extension — so every
// asset URL carries that base. During `vite dev`, /api is proxied to
// a local aemarket (`aemarket serve --dev-login <login>`).
export default defineConfig({
  base: "/",
  plugins: [react(), keepDist()],
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
  server: {
    port: 5174,
    proxy: {
      "/api": { target: "http://127.0.0.1:8790" },
    },
  },
});
