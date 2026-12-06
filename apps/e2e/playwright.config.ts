import { defineConfig } from "@playwright/test";

// The suite drives the real stack (nginx -> web + api -> postgres) started by ./run.sh.
// It uses the machine's installed Google Chrome, so no browser download is needed.
export default defineConfig({
  testDir: "./tests",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  // Specs share one database and build on each other, so they run in order on one worker.
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: process.env.E2E_BASE_URL ?? "http://localhost:8088",
    channel: "chrome",
    locale: "th-TH",
    timezoneId: "Asia/Bangkok",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
});
