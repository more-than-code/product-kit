import { afterAll } from "vitest";

// bits-ui restores the body's scroll lock on a timer (24 ms) after the last dialog or sheet
// closes. If a test file ends sooner, jsdom is gone when the timer fires and Vitest reports
// "document is not defined" as an unhandled error. Let pending timers run before teardown.
afterAll(() => new Promise((resolve) => setTimeout(resolve, 50)));
