const assert = require("node:assert/strict");
const { spawn } = require("node:child_process");
const { createRequire } = require("node:module");
const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");
const net = require("node:net");

const electronBinary = process.env.LISA_E2E_ELECTRON_BIN || require("electron");
const electronDirectory = __dirname;
const timeoutMs = 45_000;
const playwrightRequire = createRequire(require.resolve("@playwright/mcp"));
const { chromium } = playwrightRequire("playwright");

async function unusedPort() {
  const server = net.createServer();
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  const { port } = server.address();
  await new Promise((resolve, reject) => server.close((error) => error ? reject(error) : resolve()));
  return port;
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitForRendererPage(browser, child, getDiagnostics) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error(`Electron exited early (${child.exitCode}). ${getDiagnostics().trim().split(/\r?\n/u).slice(-12).join(" | ")}`);
    try {
      const pages = browser.contexts().flatMap((context) => context.pages());
      const page = pages.find((candidate) => /(?:^|\/)out\/index\.html(?:[?#]|$)/iu.test(candidate.url())) ||
        pages.find((candidate) => candidate.url().startsWith("file:")) || pages[0];
      if (page) return page;
    } catch {}
    await sleep(250);
  }
  throw new Error("Electron renderer did not expose its local debugging endpoint.");
}

async function waitForDebugEndpoint(port, child, getDiagnostics) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error(`Electron exited before opening CDP (${child.exitCode}). ${getDiagnostics().trim().split(/\r?\n/u).slice(-12).join(" | ")}`);
    try {
      const response = await fetch(`http://127.0.0.1:${port}/json/version`);
      if (response.ok) return;
    } catch {}
    await sleep(250);
  }
  throw new Error(`Electron did not open CDP on port ${port}. ${getDiagnostics().trim().split(/\r?\n/u).slice(-12).join(" | ")}`);
}

async function waitForRenderer(page) {
  await page.waitForFunction(() => Boolean(window.lisa && document.querySelector("#hud-drawer") && document.querySelector("#agent-task-dashboard-root")), null, { timeout: timeoutMs });
}

async function terminateProcessTree(child) {
  if (child.exitCode !== null) return;
  const exited = new Promise((resolve) => child.once("exit", resolve));
  const killer = spawn("taskkill.exe", ["/PID", String(child.pid), "/T", "/F"], { stdio: "ignore", windowsHide: true });
  await Promise.race([
    new Promise((resolve) => killer.once("exit", resolve)),
    sleep(5_000),
  ]);
  if (child.exitCode === null) child.kill();
  await Promise.race([exited, sleep(5_000)]);
}

async function removeTemporaryTree(root) {
  const resolved = path.resolve(root);
  const allowedPrefix = path.resolve(os.tmpdir()) + path.sep;
  assert.ok(resolved.startsWith(allowedPrefix), "smoke cleanup must remain inside the OS temporary directory");
  assert.ok(path.basename(resolved).startsWith("lisa-phase3-smoke-"), "smoke cleanup must target its own temporary profile");
  const deadline = Date.now() + 10_000;
  while (true) {
    try {
      await fs.rm(resolved, { recursive: true, force: true });
      return;
    } catch (error) {
      if (!new Set(["EBUSY", "EPERM", "ENOTEMPTY"]).has(error.code) || Date.now() >= deadline) throw error;
      await sleep(250);
    }
  }
}

async function main() {
  const tempRoot = await fs.mkdtemp(path.join(os.tmpdir(), "lisa-phase3-smoke-"));
  const resolvedTempRoot = path.resolve(tempRoot);
  const tempParent = path.resolve(os.tmpdir()) + path.sep;
  assert.ok(resolvedTempRoot.startsWith(tempParent), "smoke cleanup must remain inside the OS temporary directory");
  const workspace = path.join(tempRoot, "workspace");
  const profile = path.join(tempRoot, "profile");
  const appData = path.join(tempRoot, "roaming");
  await Promise.all([workspace, profile, appData].map((directory) => fs.mkdir(directory, { recursive: true })));
  const port = await unusedPort();
  const environment = {
    ...process.env,
    LISA_E2E_TEST_MODE: "1",
    LISA_E2E_TEST_WORKSPACE: workspace,
    LISA_E2E_TEST_APPDATA: appData,
    LISA_E2E_TEST_TEMP: tempRoot,
    LISA_DB_PATH: path.join(tempRoot, "lisa.db"),
    LISA_DISABLE_DESKTOP_WATCHER: "1",
    LISA_AI_PROVIDER: "ollama",
    LISA_AGENT_PLANNER_PROVIDER: "ollama",
    ELECTRON_ENABLE_LOGGING: "1",
  };
  delete environment.GEMINI_API_KEY;
  delete environment.OPENAI_API_KEY;
  delete environment.ELECTRON_RUN_AS_NODE;
  const child = spawn(electronBinary, [`--user-data-dir=${profile}`, `--remote-debugging-port=${port}`, "--remote-allow-origins=*", "."], {
    cwd: electronDirectory,
    env: environment,
    stdio: ["ignore", "pipe", "pipe"],
    windowsHide: false,
  });
  let diagnostics = "";
  for (const stream of [child.stdout, child.stderr]) {
    stream.setEncoding("utf8");
    stream.on("data", (chunk) => { diagnostics = (diagnostics + chunk).slice(-8_000); });
  }
  let browser;
  let result;
  try {
    await waitForDebugEndpoint(port, child, () => diagnostics);
    browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`, { timeout: timeoutMs });
    const page = await waitForRendererPage(browser, child, () => diagnostics);
    const runtimeProbe = await page.evaluate(() => 1 + 1);
    assert.equal(runtimeProbe, 2, "renderer JavaScript runtime must answer the debugger probe");
    await waitForRenderer(page);
    const voiceSettings = await page.evaluate(() => window.lisa.getVoiceSettings());
    assert.equal(voiceSettings.listeningEnabled, false, "test mode must not start microphone capture");
    assert.equal(voiceSettings.muted, true, "test mode must remain muted");
    assert.equal(voiceSettings.startAtLogin, false, "test mode must not enable login startup");
    assert.equal(voiceSettings.voiceEngine, "offline", "test mode must not start online voice providers");

    const dashboard = await page.evaluate(() => window.lisa.getAgentDashboard());
    assert.equal(dashboard.error, undefined, dashboard.error || "agent dashboard request failed");
    assert.ok(Array.isArray(dashboard.data?.tasks), "dashboard response must include task history");
    assert.ok(Array.isArray(dashboard.data?.approvals), "dashboard response must include pending approvals");
    assert.ok(Array.isArray(dashboard.data?.tools), "dashboard response must include tool health");

    await page.locator('[data-open-drawer="apps"]').click();
    const visiblePanel = await page.locator("[data-drawer-pane=apps].is-active .agent-task-dashboard h2").textContent().then((text) => text?.includes("Agent task history"));
    assert.equal(visiblePanel, true, "Apps & Tasks tab must render the agent task panel");
    result = { tasks: dashboard.data.tasks.length, approvals: dashboard.data.approvals.length, tools: dashboard.data.tools.length };
  } catch (error) {
    const tail = diagnostics.trim().split(/\r?\n/u).filter(Boolean).slice(-8);
    if (tail.length) error.message += ` Electron log tail: ${tail.join(" | ")}`;
    throw error;
  } finally {
    await browser?.close();
    await terminateProcessTree(child);
    await removeTemporaryTree(tempRoot);
  }
  console.log(`Electron desktop smoke passed: voice disabled, isolated profile, dashboard IPC, task panel rendered (${result.tasks} tasks, ${result.approvals} approvals, ${result.tools} tools).`);
}

main().catch((error) => {
  console.error(`Electron desktop smoke failed: ${error.message}`);
  process.exitCode = 1;
});
