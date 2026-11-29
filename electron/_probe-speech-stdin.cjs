const { spawn } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");
const readline = require("node:readline");

const logPath = path.join(__dirname, "..", "debug-d05751.log");
function log(obj) {
  fs.appendFileSync(logPath, `${JSON.stringify({ sessionId: "d05751", timestamp: Date.now(), ...obj })}\n`);
}

const mode = process.argv[2] || "console";
const script = mode === "stream"
  ? [
    "$ErrorActionPreference = 'Continue'",
    "try {",
    "  $stdin = New-Object System.IO.StreamReader([Console]::OpenStandardInput())",
    "  $stdout = New-Object System.IO.StreamWriter([Console]::OpenStandardOutput())",
    "  $stdout.AutoFlush = $true",
    "  $stdout.WriteLine('JARVIS_READY')",
    "  $line = $stdin.ReadLine()",
    "  if ($null -eq $line) { $stdout.WriteLine('JARVIS_EOF'); }",
    "  else { $stdout.WriteLine('JARVIS_GOT:' + $line.Length) }",
    "} catch {",
    "  [Console]::Error.WriteLine($_.Exception.Message)",
    "}",
  ].join("\n")
  : [
    "$ErrorActionPreference = 'Continue'",
    "try {",
    "  [Console]::Out.WriteLine('JARVIS_READY')",
    "  [Console]::Out.Flush()",
    "  $line = [Console]::In.ReadLine()",
    "  if ($null -eq $line) { [Console]::Out.WriteLine('JARVIS_EOF') }",
    "  else { [Console]::Out.WriteLine('JARVIS_GOT:' + $line.Length) }",
    "  [Console]::Out.Flush()",
    "} catch {",
    "  [Console]::Out.WriteLine('JARVIS_ERROR:' + $_.Exception.Message)",
    "  [Console]::Out.Flush()",
    "}",
  ].join("\n");

const encoded = Buffer.from(script, "utf16le").toString("base64");
const powershell = path.join(process.env.SystemRoot || "C:\\Windows", "System32", "WindowsPowerShell", "v1.0", "powershell.exe");
const child = spawn(powershell, ["-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encoded], {
  windowsHide: true,
  stdio: ["pipe", "pipe", "pipe"],
});

let stdout = "";
let stderr = "";
child.stdout.setEncoding("utf8");
child.stderr.setEncoding("utf8");
child.stdout.on("data", (chunk) => {
  stdout += chunk;
  log({ location: "probe-speech-stdin.cjs", message: "stdout-chunk", data: { mode, chunk: String(chunk).slice(0, 300) }, hypothesisId: "E" });
});
child.stderr.on("data", (chunk) => {
  stderr += chunk;
  log({ location: "probe-speech-stdin.cjs", message: "stderr-chunk", data: { mode, chunk: String(chunk).slice(0, 300) }, hypothesisId: "E" });
});

const lines = readline.createInterface({ input: child.stdout });
lines.on("line", (line) => {
  log({ location: "probe-speech-stdin.cjs", message: "stdout-line", data: { mode, line: String(line).trim() }, hypothesisId: "E" });
  if (String(line).trim() === "JARVIS_READY") {
    const request = `${JSON.stringify({ text: Buffer.from("hi", "utf16le").toString("base64"), voice: "" })}\n`;
    const ok = child.stdin.write(request);
    child.stdin.end();
    log({ location: "probe-speech-stdin.cjs", message: "wrote-stdin", data: { mode, bytes: request.length, ok }, hypothesisId: "E" });
  }
});

child.on("close", (code) => {
  log({ location: "probe-speech-stdin.cjs", message: "closed", data: { mode, code, stdout: stdout.slice(0, 400), stderr: stderr.slice(0, 400) }, hypothesisId: "E" });
});

setTimeout(() => {
  log({ location: "probe-speech-stdin.cjs", message: "timeout-kill", data: { mode, stdout: stdout.slice(0, 400), stderr: stderr.slice(0, 400) }, hypothesisId: "E" });
  try { child.kill(); } catch {}
}, 8000);
