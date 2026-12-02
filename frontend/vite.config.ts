import { defineConfig, type Plugin } from "vite";
import wails from "@wailsio/runtime/plugins/vite";

// KaTeX's stylesheet lists each font as woff2, woff and ttf. WebView2 /
// WebKitGTK / WKWebView all read woff2: drop the others so they are not
// bundled into the binary.
function katexWoff2Only(): Plugin {
  return {
    name: "katex-woff2-only",
    enforce: "pre",
    transform(code, id) {
      if (!/katex(\.min)?\.css$/.test(id.split("?")[0])) return null;
      return code.replace(/,\s*url\([^)]*\.(?:woff|ttf)\)\s*format\("(?:woff|truetype)"\)/g, "");
    },
  };
}

// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [katexWoff2Only(), wails("./bindings")],
});
