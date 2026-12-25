const test = require("node:test");
const assert = require("node:assert/strict");
const path = require("node:path");
const { applyE2EVoicePreferences, e2eWorkspacePath, isE2ETestMode } = require("./e2e-test-mode.cjs");

test("E2E mode is opt-in and leaves normal preferences unchanged", () => {
  const preferences = { listeningEnabled: true, muted: false, startAtLogin: true, voiceEngine: "auto", communicationMode: "two-way" };
  assert.equal(isE2ETestMode({}), false);
  assert.equal(applyE2EVoicePreferences(preferences, {}), preferences);
  assert.equal(e2eWorkspacePath({}, "C:/temp"), null);
});

test("E2E mode disables microphone and login startup and isolates workspace", () => {
  const environment = { LISA_E2E_TEST_MODE: "1", LISA_E2E_TEST_WORKSPACE: "C:/temp/lisa-e2e/workspace" };
  assert.equal(isE2ETestMode(environment), true);
  assert.deepEqual(applyE2EVoicePreferences({
    listeningEnabled: true, muted: false, startAtLogin: true, voiceEngine: "auto", communicationMode: "two-way",
    alwaysAllowDesktop: true, autoStartObservation: true, geminiScreenSharingAuthorized: true,
  }, environment), {
    listeningEnabled: false,
    muted: true,
    startAtLogin: false,
    voiceEngine: "offline",
    communicationMode: "one-way",
    alwaysAllowDesktop: false,
    autoStartObservation: false,
    geminiScreenSharingAuthorized: false,
  });
  assert.equal(e2eWorkspacePath(environment), path.resolve(environment.LISA_E2E_TEST_WORKSPACE));
});

test("E2E mode uses a temporary workspace when no override is set", () => {
  assert.equal(e2eWorkspacePath({ LISA_E2E_TEST_MODE: "1" }, "C:/temp"), path.resolve("C:/temp/LISA-E2E-Workspace"));
});
