import { defineConfig } from "vitest/config";
import path from "node:path";

export default defineConfig({
  // tsconfig says jsx "preserve" (Next compiles it); tests need it compiled.
  oxc: { jsx: { runtime: "automatic" } },
  test: {
    environment: "node",
    globals: false,
    include: [
      "lib/**/*.{test,spec}.{ts,tsx}",
      "app/**/*.{test,spec}.{ts,tsx}",
    ],
    exclude: ["**/node_modules/**", "**/tests/e2e/**", "**/tests/operator/**", "**/.next/**"],
  },
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "."),
      "@repo/ui/watermark": path.resolve(__dirname, "../../packages/ui/src/watermark.ts"),
      "@repo/ui/user-message": path.resolve(__dirname, "../../packages/ui/src/user-message.ts"),
      "@repo/ui/maintenance": path.resolve(__dirname, "../../packages/ui/src/maintenance.ts"),
      "@repo/ui/status-label": path.resolve(__dirname, "../../packages/ui/src/status-label.ts"),
    },
  },
});
