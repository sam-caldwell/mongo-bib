import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests",
  reporter: "list",
  // Runs against the live local stack (Mongo replica set + API/UI containers),
  // so allow a retry to absorb container/replica-set cold-start timing.
  retries: process.env.CI ? 2 : 1,
  forbidOnly: true, // fail if a stray test.only is committed
  // Serial: tests share one live backend and mutate real data (e.g. entry
  // counts), so concurrent runs would race. Single worker keeps them isolated.
  workers: 1,
  fullyParallel: false,
  timeout: 20_000,
  expect: { timeout: 7_500 },
});
