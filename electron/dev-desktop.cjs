const { spawn } = require("node:child_process");
const path = require("node:path");

const root = __dirname;
const rendererUrl = "http://127.0.0.1:3000";
const nextCli = path.join(root, "node_modules", "next", "dist", "bin", "next");
const electron = require("electron");
require("./prepare-frontend.cjs");
const next = spawn(process.execPath, [nextCli, "dev", "--hostname", "127.0.0.1", "--port", "3000"], {
  cwd: root,
  stdio: "inherit",
});
let desktop;
let stopping = false;

async function waitForRenderer() {
  const deadline = Date.now() + 120_000;
  while (Date.now() < deadline && !stopping) {
    try {
      const response = await fetch(rendererUrl);
      if (response.ok) return;
    } catch {}
    await new Promise((resolve) => setTimeout(resolve, 400));
  }
  throw new Error("Next.js did not become ready within two minutes.");
}

function stop() {
  if (stopping) return;
  stopping = true;
  next.kill();
  if (desktop && !desktop.killed) desktop.kill();
}

process.on("SIGINT", stop);
process.on("SIGTERM", stop);
next.once("exit", (code) => {
  if (!stopping) {
    console.error(`Next.js exited with code ${code}.`);
    stop();
    process.exitCode = code ?? 1;
  }
});

void waitForRenderer()
  .then(() => {
    if (stopping) return;
    desktop = spawn(electron, ["."], {
      cwd: root,
      stdio: "inherit",
      env: { ...process.env, JARVIS_RENDERER_URL: rendererUrl },
    });
    desktop.once("exit", () => stop());
  })
  .catch((error) => {
    console.error(error.message);
    stop();
    process.exitCode = 1;
  });
