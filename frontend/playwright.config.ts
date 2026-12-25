import { defineConfig, devices } from '@playwright/test';
import path from 'path';
import { fileURLToPath } from 'url';

// Get __dirname equivalent in ES modules
const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

// Get the project root (parent of frontend)
const projectRoot = path.resolve(__dirname, '..');
const backendDir = path.join(projectRoot, 'backend-go');
// Dedicated data directory for e2e runs: the real TUI saves live in
// ../data — tests must never read or delete those.
const dataDir = path.join(projectRoot, 'data-e2e');

/**
 * @see https://playwright.dev/docs/test-configuration
 */
export default defineConfig({
  testDir: './e2e/specs',
  
  // Run tests sequentially to prevent game file conflicts
  fullyParallel: false,

  // Fail the build on CI if you accidentally left test.only in the source code
  forbidOnly: !!process.env.CI,

  // Retry on CI only
  retries: process.env.CI ? 2 : 0,

  // Always sequential: spec files share the data-e2e/ dir and each file's
  // cleanup wipes it — parallel workers race on it (observed flake).
  workers: 1,
  
  // Reporter to use
  reporter: 'list',
  
  // Shared settings for all the projects below
  use: {
    // Base URL to use in actions like `await page.goto('/')`
    baseURL: 'http://localhost:5173',
    
    // Collect trace when retrying the failed test
    trace: 'on-first-retry',
    
    // Screenshot on failure
    screenshot: 'only-on-failure',
    
    // Record video on failure
    video: 'retain-on-failure',
  },
  
  // Configure projects for major browsers
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
  
  // Run local dev server before starting the tests
  webServer: [
    // Start backend WebSocket server first (headless server binary)
    {
      command: `npm run build && cd "${backendDir}" && mkdir -p bin && go build -o bin/server ./cmd/server/main.go && ./bin/server -p 9998 -data-dir "${dataDir}"`,
      url: 'http://localhost:9998',
      reuseExistingServer: !process.env.CI,
      stdout: 'pipe',
      stderr: 'pipe',
      timeout: 120000,
    },
    // Then start frontend
    {
      command: 'npm run dev -- --port 5173',
      url: 'http://localhost:5173',
      reuseExistingServer: !process.env.CI,
      stdout: 'pipe',
      stderr: 'pipe',
      timeout: 120000,
    },
  ],
});
