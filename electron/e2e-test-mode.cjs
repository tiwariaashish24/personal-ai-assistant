const os = require("node:os");
const path = require("node:path");

function isE2ETestMode(environment = process.env) {
  return environment.LISA_E2E_TEST_MODE === "1";
}

function applyE2EVoicePreferences(preferences, environment = process.env) {
  if (!isE2ETestMode(environment)) return preferences;
  return {
    ...preferences,
    listeningEnabled: false,
    muted: true,
    startAtLogin: false,
    voiceEngine: "offline",
    communicationMode: "one-way",
    alwaysAllowDesktop: false,
    autoStartObservation: false,
    geminiScreenSharingAuthorized: false,
  };
}

function e2eWorkspacePath(environment = process.env, temporaryDirectory = os.tmpdir()) {
  if (!isE2ETestMode(environment)) return null;
  const configured = String(environment.LISA_E2E_TEST_WORKSPACE || "").trim();
  return path.resolve(configured || path.join(temporaryDirectory, "LISA-E2E-Workspace"));
}

module.exports = { applyE2EVoicePreferences, e2eWorkspacePath, isE2ETestMode };
