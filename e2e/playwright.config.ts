import { defineConfig } from "@playwright/test";

const port = process.env.ATHENAEUM_E2E_PORT ?? "8091";
const origin = `http://localhost:${port}`;
const accountsPort = process.env.ATHENAEUM_E2E_ACCOUNTS_PORT ?? "8092";
const accountsOrigin = `http://localhost:${accountsPort}`;

export default defineConfig({
  testDir: "tests",
  fullyParallel: false,
  workers: 1,
  reporter: "list",
  timeout: 30_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL: origin,
    channel: process.env.ATHENAEUM_E2E_CHANNEL ?? "chrome",
    trace: "retain-on-failure",
  },
  // Two servers: the one every test but the accounts' talks to, which
  // runs without accounts as the macOS app does, and one that makes
  // people sign in.
  webServer: [
    {
      command: "sh start-server.sh",
      url: `${origin}/api/health`,
      reuseExistingServer: false,
      timeout: 180_000,
    },
    {
      command: "sh start-server.sh",
      env: { ATHENAEUM_E2E_PORT: accountsPort, ATHENAEUM_E2E_WORK: ".work-accounts", ATHENAEUM_USERS: "1" },
      url: `${accountsOrigin}/api/health`,
      reuseExistingServer: false,
      timeout: 180_000,
    },
  ],
});
