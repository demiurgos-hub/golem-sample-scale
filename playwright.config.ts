import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "tests",
  testMatch: "*.spec.ts",
  workers: 1,
  timeout: 65000,
  expect: { timeout: 8000 },
  use: {
    viewport: { width: 1280, height: 720 },
    screenshot: "only-on-failure",
  },
  webServer: ["nearby", "empty"].map((profile, i) => {
    const addr = "127.0.0.1:" + (8125 + i);
    return {
      command: "go run ./cmd/server -profile " + profile,
      url: "http://" + addr + "/api/realtime-config",
      env: { GOLEM_ADDR: addr, GOLEM_HTTP_ADDR: addr, GOWORK: "off" },
      timeout: 60000,
    };
  }),
});
