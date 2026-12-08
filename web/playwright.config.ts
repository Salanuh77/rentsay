import { defineConfig, devices } from "@playwright/test";
export default defineConfig({
  testDir: "./tests/e2e",
  timeout: 30000,
  workers: 2,
  fullyParallel: true,
  reporter: "list",
  use: {
    baseURL: "http://127.0.0.1:4311",
    trace: "retain-on-failure",
    channel: process.env.PLAYWRIGHT_CHANNEL,
    launchOptions: {
      args: ["--host-resolver-rules=MAP maps.googleapis.com ~NOTFOUND"],
    },
  },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    {
      name: "mobile",
      use: { ...devices["iPhone 13"], defaultBrowserType: "chromium" },
    },
  ],
  webServer: [
    {
      command: "node tests/fixture-api.mjs",
      url: "http://127.0.0.1:4312/api/health",
      timeout: 30000,
    },
    {
      command: "node .next/standalone/server.js",
      url: "http://127.0.0.1:4311/account",
      timeout: 90000,
      env: {
        PORT: "4311",
        HOSTNAME: "127.0.0.1",
        API_ORIGIN: "http://127.0.0.1:4312",
        PUBLIC_ORIGIN: "http://127.0.0.1:4311",
        MAPS_EMBED_BROWSER_KEY: "fixture-only",
      },
    },
  ],
});
