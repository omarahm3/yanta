import path from "path";
import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@wailsio/runtime": path.resolve(__dirname, "./vitest.wailsRuntime.ts"),
      "@/app": path.resolve(__dirname, "./src/app/index.ts"),
      "@": path.resolve(__dirname, "./src"),
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: "./vitest.setup.ts",
    globals: true,
    css: false,
    pool: "forks",
    execArgv: ["--max-old-space-size=8192"],
    testTimeout: 5000,
    coverage: {
      provider: "v8",
      include: ["src/**/*.{ts,tsx}"],
      exclude: ["src/**/*.test.{ts,tsx}", "src/**/__tests__/**", "src/**/*.d.ts"],
      reporter: ["text-summary"],
      thresholds: { lines: 60 },
    },
  },
});
