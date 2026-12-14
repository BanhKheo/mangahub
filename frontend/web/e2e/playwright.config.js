import { defineConfig, devices } from "@playwright/test";

// Smoke tests (A-15) against a running MangaHub:
//   docker compose up --build              (serves http://localhost:8080/ui/)
//   cd frontend/web/e2e && npm install && npx playwright install chromium
//   npm test
// BASE_URL points elsewhere (for example a local server on another port);
// PW_CHANNEL=chrome uses the installed Google Chrome instead of a download.
// Chapters come from MangaDex, so the reader tests need internet access.
export default defineConfig({
  testDir: ".",
  timeout: 90_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [["list"]],
  use: {
    baseURL: process.env.BASE_URL || "http://localhost:8080/ui/",
    ...devices["Desktop Chrome"],
    channel: process.env.PW_CHANNEL || undefined,
    trace: "retain-on-failure",
  },
});
