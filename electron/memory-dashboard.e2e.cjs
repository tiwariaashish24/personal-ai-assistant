const assert = require("node:assert/strict");
const { spawn } = require("node:child_process");
const { createRequire } = require("node:module");
const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");
const net = require("node:net");

const electronDir = __dirname;
const electronBinary = process.env.LISA_E2E_ELECTRON_BIN || require("electron");
const playwrightRequire = createRequire(require.resolve("@playwright/mcp"));
const { chromium } = playwrightRequire("playwright");
const timeoutMs = 45_000;

async function unusedPort() {
  const server = net.createServer();
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  const { port } = server.address();
  await new Promise((resolve, reject) => server.close((err) => (err ? reject(err) : resolve())));
  return port;
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function waitForDebugEndpoint(port, child, getDiagnostics) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`Electron exited early (${child.exitCode}): ${getDiagnostics().slice(-1500)}`);
    }
    try {
      const response = await fetch(`http://127.0.0.1:${port}/json/version`);
      if (response.ok) return;
    } catch {}
    await sleep(250);
  }
  throw new Error(`CDP endpoint did not open on port ${port}`);
}

async function waitForRendererPage(browser, child, getDiagnostics) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`Electron exited early (${child.exitCode}): ${getDiagnostics().slice(-1500)}`);
    }
    try {
      const pages = browser.contexts().flatMap((context) => context.pages());
      const page = pages.find((p) => /(?:^|\/)out\/index\.html(?:[?#]|$)/iu.test(p.url())) ||
        pages.find((p) => p.url().startsWith("file:")) || pages[0];
      if (page) return page;
    } catch {}
    await sleep(250);
  }
  throw new Error("Electron renderer page did not become available.");
}

async function terminateProcessTree(child) {
  if (child.exitCode !== null) return;
  const exited = new Promise((resolve) => child.once("exit", resolve));
  const killer = spawn("taskkill.exe", ["/PID", String(child.pid), "/T", "/F"], { stdio: "ignore", windowsHide: true });
  await Promise.race([new Promise((resolve) => killer.once("exit", resolve)), sleep(5_000)]);
  if (child.exitCode === null) child.kill();
  await Promise.race([exited, sleep(5_000)]);
}

async function removeTempRoot(root) {
  const resolved = path.resolve(root);
  const allowedPrefix = path.resolve(os.tmpdir()) + path.sep;
  assert.ok(resolved.startsWith(allowedPrefix), "cleanup must remain inside OS temp directory");
  assert.ok(path.basename(resolved).startsWith("lisa-memory-ui-e2e-"), "cleanup must target own temp dir");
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
  const tempRoot = await fs.mkdtemp(path.join(os.tmpdir(), "lisa-memory-ui-e2e-"));
  const workspace = path.join(tempRoot, "workspace");
  const profile = path.join(tempRoot, "profile");
  const appData = path.join(tempRoot, "roaming");
  await Promise.all([workspace, profile, appData].map((d) => fs.mkdir(d, { recursive: true })));
  const port = await unusedPort();
  const env = {
    ...process.env,
    LISA_E2E_TEST_MODE: "1",
    LISA_E2E_TEST_WORKSPACE: workspace,
    LISA_E2E_TEST_APPDATA: appData,
    LISA_E2E_TEST_TEMP: tempRoot,
    LISA_DB_PATH: path.join(tempRoot, "lisa.db"),
    LISA_DISABLE_DESKTOP_WATCHER: "1",
    LISA_AI_PROVIDER: "ollama",
    OLLAMA_BASE_URL: "http://127.0.0.1:19999",
    ELECTRON_ENABLE_LOGGING: "1",
  };
  delete env.GEMINI_API_KEY;
  delete env.OPENAI_API_KEY;
  delete env.ELECTRON_RUN_AS_NODE;

  const child = spawn(electronBinary, [`--user-data-dir=${profile}`, `--remote-debugging-port=${port}`, "--remote-allow-origins=*", "."], {
    cwd: electronDir,
    env,
    stdio: ["ignore", "pipe", "pipe"],
    windowsHide: true,
  });
  let diagnostics = "";
  for (const stream of [child.stdout, child.stderr]) {
    stream.setEncoding("utf8");
    stream.on("data", (chunk) => { diagnostics = (diagnostics + chunk).slice(-8_000); });
  }

  let browser;
  const consoleErrors = [];
  const pageErrors = [];
  try {
    await waitForDebugEndpoint(port, child, () => diagnostics);
    browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`, { timeout: timeoutMs });
    const page = await waitForRendererPage(browser, child, () => diagnostics);
    page.on("console", (msg) => { if (msg.type() === "error") consoleErrors.push(msg.text()); });
    page.on("pageerror", (err) => pageErrors.push(err.message));

    await page.waitForFunction(() => Boolean(window.lisa?.getMemoryDashboard && document.querySelector(".mg-panel")), null, { timeout: timeoutMs });

    // Open drawer pane if dashboard sits inside one
    const pane = await page.evaluate(() => document.querySelector(".mg-panel")?.closest("[data-drawer-pane]")?.getAttribute("data-drawer-pane") || null);
    if (pane) {
      await page.locator(`[data-open-drawer="${pane}"]`).click();
      await sleep(250);
    }

    // 1. Create two memory nodes through the real form (including confidence 0 regression check)
    const nodeForm = page.locator(".mg-forms-grid .mg-form-card").first();
    await nodeForm.locator('input[placeholder="Memory name"]').fill("Aurora");
    await nodeForm.locator("select").selectOption("project");
    await nodeForm.locator('input[placeholder="Description / fact"]').fill("Desktop AI project");
    await nodeForm.locator('input[type="number"]').nth(0).fill("0.95");
    await nodeForm.locator('input[type="number"]').nth(1).fill("0.9");
    await nodeForm.locator('button[type="submit"]').click();
    await page.locator(".mg-alert.is-ok", { hasText: /Added memory "Aurora"/i }).waitFor({ timeout: 10_000 });

    await nodeForm.locator('input[placeholder="Memory name"]').fill("ZeroConfNote");
    await nodeForm.locator("select").selectOption("technology");
    await nodeForm.locator('input[placeholder="Description / fact"]').fill("Low confidence test");
    await nodeForm.locator('input[type="number"]').nth(0).fill("0");
    await nodeForm.locator('input[type="number"]').nth(1).fill("0");
    await nodeForm.locator('button[type="submit"]').click();
    await page.locator(".mg-alert.is-ok", { hasText: /Added memory "ZeroConfNote"/i }).waitFor({ timeout: 10_000 });

    // Assert confidence 0 and importance 0 were preserved (not reset to 0.9 / 0.7)
    const zeroMeta = await page.locator(".mg-inspector .mg-meta").textContent();
    assert.match(zeroMeta, /Confidence:\s*0%/i, `Expected Confidence: 0%, got: ${zeroMeta}`);
    assert.match(zeroMeta, /Importance:\s*0%/i, `Expected Importance: 0%, got: ${zeroMeta}`);

    // 2. Rename & recategorize existing node by ID (regression check for UNIQUE constraint)
    await page.locator(".mg-inspector button", { hasText: /^Edit$/i }).click();
    await nodeForm.locator('input[placeholder="Memory name"]').fill("GoLang");
    await nodeForm.locator("select").selectOption("skill");
    await nodeForm.locator('input[placeholder="Description / fact"]').fill("Renamed skill");
    await nodeForm.locator('button[type="submit"]').click();
    await page.locator(".mg-alert.is-ok", { hasText: /Updated memory "GoLang"/i }).waitFor({ timeout: 10_000 });
    assert.equal(await page.locator(".mg-inspector h3").textContent(), "GoLang");

    // 3. Create relationship between Aurora and GoLang
    const edgeForm = page.locator(".mg-forms-grid .mg-form-card").nth(1);
    const nodes = await page.evaluate(async () => (await window.lisa.getMemoryDashboard("")).data.graph.nodes);
    assert.equal(nodes.length, 2, "expected 2 nodes after rename (no duplicate)");
    const aurora = nodes.find((n) => n.name === "Aurora");
    const golang = nodes.find((n) => n.name === "GoLang");
    assert.ok(aurora && golang, "expected Aurora and GoLang in SQLite");
    await edgeForm.locator("select").nth(0).selectOption(aurora.id);
    await edgeForm.locator("select").nth(1).selectOption(golang.id);
    await edgeForm.locator('input[placeholder*="USES"]').fill("USES");
    await edgeForm.locator('button[type="submit"]').click();
    await page.locator(".mg-alert.is-ok", { hasText: /Relationship created/i }).waitFor({ timeout: 10_000 });

    // 4. Verify live WebGL 3D canvas rendered
    const canvasReady = await page.evaluate(async () => {
      const deadline = Date.now() + 10_000;
      while (Date.now() < deadline) {
        const c = document.querySelector(".mg3d-container canvas");
        if (c && c.width > 0 && c.height > 0) {
          const gl = c.getContext("webgl2") || c.getContext("webgl");
          if (gl) return { width: c.width, height: c.height };
        }
        await new Promise((r) => setTimeout(r, 200));
      }
      return null;
    });
    assert.ok(canvasReady, "expected real WebGL 3D graph canvas with non-zero size");

    // 5. Filter by category pill and reset
    await page.locator("button.mg-pill", { hasText: /project/i }).click();
    assert.equal(await page.locator(".mg-edge-chip").count(), 0, "single-category filter hides cross-category edge");
    await page.locator("button.mg-pill", { hasText: /^All/i }).click();
    assert.equal(await page.locator(".mg-edge-chip").count(), 1, "All pill restores edge");

    // 6. Select edge chip and edit relationship
    await page.locator(".mg-edge-chip").first().click();
    await page.locator(".mg-inspector input").first().fill("BUILT_WITH");
    await page.locator('.mg-inspector button[type="submit"]', { hasText: /Save link/i }).click();
    await page.locator(".mg-alert.is-ok", { hasText: /Relationship updated/i }).waitFor({ timeout: 10_000 });
    assert.match(await page.locator(".mg-edge-chip").first().textContent(), /BUILT_WITH/);

    // 7. Queue a sensitive fact via NL command, verify Approvals tab, approve/reject
    const sens1 = await page.evaluate(() => window.lisa.executeCommand("Remember that my email is ui-e2e@example.com"));
    const sens2 = await page.evaluate(() => window.lisa.executeCommand("Remember that my phone number is +1-555-014-8899"));
    assert.match(sens1.output, /approval/i);
    assert.match(sens2.output, /approval/i);
    await page.locator(".mg-search button.mg-secondary").click(); // Reset triggers refresh
    await sleep(300);
    await page.locator('button[role="tab"]', { hasText: /Approvals/i }).click();
    await page.locator(".mg-queue-item").first().waitFor({ timeout: 10_000 });
    assert.equal(await page.locator(".mg-queue-item").count(), 2, "expected 2 sensitive pending items");
    await page.locator(".mg-queue-item").first().locator("button", { hasText: /^Approve$/i }).click();
    await page.locator(".mg-alert.is-ok", { hasText: /approved/i }).waitFor({ timeout: 10_000 });
    assert.equal(await page.locator(".mg-queue-item").count(), 1, "1 pending item should remain after approving one");

    // 8. Insights tab -> click row -> Expand 2-hop
    await page.locator('button[role="tab"]', { hasText: /Insights/i }).click();
    await page.locator(".mg-insight-row", { hasText: "Aurora" }).first().click();
    await page.locator(".mg-inspector button", { hasText: /Expand 2-hop/i }).click();
    await page.locator(".mg-expand-banner").waitFor({ timeout: 10_000 });
    await page.locator(".mg-expand-banner button", { hasText: /Show full graph/i }).click();

    // 8b. Phase 5 & 5.1 tabs: Profile, Projects, Timeline, Routines, Proactive
    await page.locator('button[role="tab"]', { hasText: /^Profile$/i }).click();
    await page.locator('input[placeholder="Full name"]').fill("Aarav E2E");
    await page.locator('button[type="submit"]', { hasText: /Save profile/i }).click();
    await page.locator(".mg-alert.is-ok", { hasText: /Personal profile/i }).waitFor({ timeout: 10_000 });

    await page.locator('button[role="tab"]', { hasText: /^Projects$/i }).click();
    await page.locator('input[placeholder="Project name"]').fill("Aurora");
    await page.locator('input[placeholder="Active task"]').fill("Phase 5.1 UI check");
    await page.locator('button[type="submit"]', { hasText: /Save checkpoint/i }).click();
    await page.locator(".mg-alert.is-ok", { hasText: /checkpoint saved/i }).waitFor({ timeout: 10_000 });

    await page.locator('button[role="tab"]', { hasText: /^Timeline$/i }).click();
    await page.locator('input[placeholder="Episode title"]').fill("Phase 5 E2E event");
    await page.locator('input[placeholder*="Summary"]').fill("Recorded during Playwright verification");
    await page.locator('button[type="submit"]', { hasText: /Save episode/i }).click();
    await page.locator(".mg-alert.is-ok", { hasText: /Episode recorded/i }).waitFor({ timeout: 10_000 });
    assert.ok(await page.locator(".mg-queue-item", { hasText: "Phase 5 E2E event" }).isVisible());

    await page.locator('button[role="tab"]', { hasText: /^Routines$/i }).click();
    await page.locator("h3", { hasText: /Learned Routines/i }).waitFor({ timeout: 10_000 });

    await page.locator('button[role="tab"]', { hasText: /^Proactive$/i }).click();
    await page.locator("button", { hasText: /Generate briefing/i }).click();
    await page.locator(".mg-queue-item", { hasText: /Daily briefing:/i }).waitFor({ timeout: 10_000 });
    await page.locator("button", { hasText: /Run consolidation now/i }).click();
    await page.locator(".mg-alert.is-ok", { hasText: /Checked \d+ nodes/i }).waitFor({ timeout: 10_000 });
    await page.locator('input[placeholder*="Explain retrieval"]').fill("Aurora");
    await page.locator('button[type="submit"]', { hasText: /^Explain$/i }).click();
    await page.locator(".mg-card p.hint strong", { hasText: "Aurora" }).first().waitFor({ timeout: 10_000 });
    await page.locator('input[placeholder*="Backup passphrase"]').fill("e2e-backup-secret-123");
    await page.locator("button", { hasText: /Export encrypted backup/i }).click();
    await page.locator(".mg-alert.is-ok", { hasText: /AES-256-GCM/i }).waitFor({ timeout: 10_000 });

    // 9. Privacy tab -> save settings + 2-step delete all (verifying pending item is also cleared)
    await page.locator('button[role="tab"]', { hasText: /Privacy/i }).click();
    await page.locator('.mg-settings-form input[type="checkbox"]').uncheck();
    await page.locator('.mg-settings-form input[type="number"]').nth(0).fill("1600");
    await page.locator('.mg-settings-form input[type="number"]').nth(1).fill("45");
    await page.locator('.mg-settings-form button[type="submit"]').click();
    await page.locator(".mg-alert.is-ok", { hasText: /privacy settings saved/i }).waitFor({ timeout: 10_000 });
    const savedSettings = await page.evaluate(async () => (await window.lisa.getMemorySettings()).data);
    assert.equal(savedSettings.automatic, false);
    assert.equal(savedSettings.requireApprovalSensitive, true);
    assert.equal(savedSettings.maxContextChars, 1600);
    assert.equal(savedSettings.staleDays, 45);

    await page.locator(".mg-settings-form button.mg-danger").click();
    assert.match(await page.locator(".mg-settings-form button.mg-danger").textContent(), /Confirm delete ALL memories/i);
    await page.locator(".mg-settings-form button.mg-danger").click();
    await page.locator(".mg-alert.is-ok", { hasText: /All memories deleted/i }).waitFor({ timeout: 10_000 });

    const finalStats = await page.evaluate(async () => (await window.lisa.getMemoryDashboard("")).data.stats);
    assert.equal(finalStats.totalNodes, 0);
    assert.equal(finalStats.totalEdges, 0);
    assert.equal(finalStats.pendingApprovals, 0, "Delete all must also clear sensitive pending approvals");
    assert.equal(consoleErrors.length, 0, `Unexpected console errors: ${consoleErrors.join(" | ")}`);
    assert.equal(pageErrors.length, 0, `Unexpected page errors: ${pageErrors.join(" | ")}`);

    console.log(`Memory dashboard E2E passed: WebGL ${canvasReady.width}x${canvasReady.height}, rename/0-score/edge-edit/filter/expand/approvals/privacy/delete-all verified with 0 console errors.`);
  } finally {
    await browser?.close();
    await terminateProcessTree(child);
    await sleep(300);
    await removeTempRoot(tempRoot);
  }
}

main().catch((error) => {
  console.error(`Memory dashboard E2E failed: ${error.message}`);
  process.exitCode = 1;
});
