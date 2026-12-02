import { writeFileSync } from "node:fs";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";

// keepDist re-creates dist/.gitkeep after every build: the Go binary embeds
// web/dist via go:embed, which needs one file present even on a fresh
// checkout that has not built the UI, and emptyOutDir would delete it.
function keepDist(): Plugin {
  return {
    name: "aeman-sales-keep-dist",
    closeBundle() {
      writeFileSync("dist/.gitkeep", "");
    },
  };
}

// The UI lives at /x/sales/ — where aeman mounts the extension — so every
// asset URL carries that base. During `vite dev`, /api/x/sales is proxied to
// a local aeman-sales (`aeman-sales serve --dev-login <login>`).
export default defineConfig({
  base: "/x/sales/",
  plugins: [react(), keepDist()],
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
  server: {
    port: 5174,
    proxy: {
      "/api/x/sales": { target: "http://127.0.0.1:8790" },
    },
  },
});
