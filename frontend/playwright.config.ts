import { defineConfig, devices } from "@playwright/test";

// E2E config: boots the real backend and Vite dev server on dedicated ports
// (8081/5174) so it never collides with a running `make dev`. Both the Go
// backend and the browser are pinned to UTC: the server anchors the working
// day and booking window to its local zone (ADR 0003), so aligning the zones
// keeps the test deterministic regardless of the machine's timezone.
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: "http://127.0.0.1:5174",
    timezoneId: "UTC",
    trace: "on-first-retry",
  },
  projects: [
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"] },
    },
  ],
  webServer: [
    {
      command: "go run ./cmd/server",
      cwd: "../backend",
      url: "http://127.0.0.1:8081/api/healthz",
      env: { PORT: "8081", TZ: "UTC" },
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
    },
    {
      command: "npm run dev -- --host 127.0.0.1 --port 5174 --strictPort",
      url: "http://127.0.0.1:5174",
      env: { API_PROXY_TARGET: "http://127.0.0.1:8081" },
      reuseExistingServer: !process.env.CI,
      timeout: 60_000,
    },
  ],
});
