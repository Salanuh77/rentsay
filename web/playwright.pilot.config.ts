import { defineConfig, devices } from "@playwright/test";

const configured = process.env.RENTSAY_PILOT_ORIGIN;
if (!configured)
  throw Error("Set RENTSAY_PILOT_ORIGIN to the pilot's HTTP(S) origin.");
const pilot = new URL(configured);
if (
  !["https:", "http:"].includes(pilot.protocol) ||
  pilot.username ||
  pilot.password ||
  pilot.pathname !== "/" ||
  pilot.search ||
  pilot.hash
) {
  throw Error("RENTSAY_PILOT_ORIGIN must be a plain HTTP(S) origin.");
}

export default defineConfig({
  testDir: "./tests/pilot",
  outputDir: "../.local/pilot-playwright-results",
  timeout: 60_000,
  expect: { timeout: 12_000 },
  workers: 2,
  reporter: "list",
  use: {
    baseURL: pilot.origin,
    browserName: "chromium",
    channel: "chrome",
    serviceWorkers: "block",
    trace: "retain-on-failure",
  },
  projects: [
    { name: "desktop-chrome", use: { ...devices["Desktop Chrome"] } },
    { name: "mobile-chrome", use: { ...devices["Pixel 7"] } },
  ],
});
