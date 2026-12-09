# LISA desktop voice assistant

## Run

Install Go and Node.js 22.12 or newer, then install the Electron and Next.js
dependencies and start the desktop app:

```powershell
cd electron
npm install
npm start
```

`npm start` builds the statically exported Next.js/TypeScript frontend and opens
it in Electron. For frontend development with hot reload, use `npm run dev`;
that starts the Next.js development server and launches the Electron window when
the UI is ready. The production desktop window loads the local `out` export, so
no web server is required after the build.

Electron's Chromium session data, including its disk cache, is stored in
`%LOCALAPPDATA%\LISA\SessionData` on Windows to keep it separate from the
roaming application data directory.
Offline speech transcripts and accepted spoken commands are printed to the
terminal that launched Electron; keep that terminal open to see them. Transcript
output is not written to a log file.
If LISA is already running from the system tray or Windows login, exit that
instance before `npm start`; the single-instance lock otherwise keeps the
background instance and its terminal output stays with its original launcher.

The app starts the Go assistant as a private JSON-lines child process. It does
not expose a network listener. File commands use the `LISA` folder in your
Documents directory by default; use **Workspace** to choose another folder.
Closing the dashboard hides it to the system tray; choose **Exit LISA** from
the tray menu to stop the assistant. The tray also controls microphone mute,
listening pause, and login startup. LISA is configured to start at Windows
login by default.

## Voice

Install the official Shruti Hindi model and the documented Cactus Windows x64
runner (both SHA-256 verified):

```powershell
Set-Location electron
npm run install:shruti
```

The installer stores `cactus.exe` and `shruti.cact` in
`%APPDATA%\LISA\voice`. Cactus 4.1.0 on Windows is documented for
file based inference; LISA launches it for each final utterance. The installed
runner's `--audio-stream` option incrementally decodes a WAV file, but does not
provide a persistent microphone session. The Cactus C API supports a loaded
model handle, but the current Windows package does not bundle or bind that
library. Shruti supports Hindi, English and Hinglish with automatic language
detection; choose English only for speech that is entirely English. Keyword
hints are written to a temporary one-term-per-line file for the local CLI.

Select **Auto**, **Online**, or **Offline** in Voice settings. Auto uses Gemini
Live when configured and falls back to local Shruti; Online requires Gemini
Live and reports connection errors; Offline keeps microphone audio local and
uses Shruti, Ollama, and Windows SAPI. Put `GEMINI_API_KEY` in the repository
root `.env`; never put it in frontend code. Optional Shruti settings are
`LISA_SHRUTI_ENGINE`, `LISA_SHRUTI_MODEL`, `LISA_SHRUTI_THREADS`, and
`LISA_SHRUTI_TIMEOUT_SECONDS`.

Select the physical input device in Settings and check the live input meter.
Capture requests echo cancellation, noise suppression, and automatic gain
control, reports AudioWorklet frames and sample rate, uses adaptive VAD, and
retries a disconnected device. Captured speech is held in memory and temporary
WAV files are deleted after inference. Windows microphone privacy settings
must allow desktop applications.
Online mode buffers microphone frames locally for up to eight seconds while
Gemini Live connects and reports if an explicit Online session fails. Auto mode
continues with Shruti during connection and sends an uncommitted, VAD-qualified
audio turn to Shruti once if a live session fails. The Diagnostics tab offers
microphone, five-second record/playback, Shruti, Gemini transport, speaker,
complete-pipeline, and sanitized export checks. The five-second test never
dispatches the transcript as a command.
**Voice and communication settings** persist in local preferences. Quiet hours,
do-not-disturb, and task announcement options only affect presentation and
speech output; permissions and sensitive action confirmations remain in the Go
backend.
## Connected applications

The **Connections** panel lists configured and connected Google accounts and
provides **Connect**, **Disconnect**, **Configure**, and **Test connection**
actions. Configure a Google Desktop OAuth client by following
[backend Google integration setup](../backend/README.md#google-integrations).
OAuth happens in the system browser; LISA listens only on a temporary
loopback callback and stores tokens in the OS credential vault.

Once connected, use natural language to search/read Gmail and manage Google
Calendar. Sending email, forwarding/replying, archiving messages, downloading
attachments, and modifying calendar events are confirmation-gated unless a
persistent permission explicitly allows the action. Moving messages to Trash
and deleting calendar events always require confirmation. Unknown recipients
always require confirmation; multiple recipients and detected sensitive data
also require confirmation. Manage recipient permissions and review activity
from the backend with `integration permissions`, `integration permission`, and
`integration activity`. The Connections panel also provides an emergency stop;
resuming communication requires confirmation.

## AI conversation

Natural-language requests and follow-up questions use Ollama by default. Install
Ollama and download the configured tool-capable model `qwen2.5:3b`, then
start the Ollama service. LISA connects to its OpenAI-compatible API at
`http://127.0.0.1:11434/v1`.

To use OpenAI instead, set these variables before starting the desktop app (or
put them in a `.env` file in the repository root or `backend` directory):

```text
LISA_AI_PROVIDER=openai
OPENAI_API_KEY=your-api-key
LISA_AI_MODEL=gpt-4o-mini
```

Optional settings are `LISA_AI_PROVIDER=ollama|openai`,
`LISA_AI_BASE_URL`, and `LISA_AI_MODEL`. Keep API keys out of source control.
Conversation context stays in memory for the lifetime of the app; **Clear**
removes both the visible transcript and that context. AI actions are limited to
opening Chrome, VS Code, or Notepad; reading, creating, and appending files
inside the selected workspace; system information; and actions on explicitly
connected Google accounts. AI cannot run shell commands or delete files. A React
portfolio starter can be scaffolded inside the workspace as a cancellable
background task and opened directly in VS Code;
check **Background tasks** for completion, then run `npm install` in that folder
before starting its Vite development server.

Use `remind 10m take a break` or ask LISA to schedule a reminder. Background
tasks run concurrently with conversations, appear in **Background tasks**, and
can be cancelled from the dashboard or with `cancel task <id>`. Completion and
reminder notifications are spoken when the configured speech output is
available. Scheduled reminders and task history live in memory only and are
lost if LISA exits or Windows restarts.

## Troubleshooting

- **Voice is Offline:** run `npm run install:shruti` and confirm the diagnostics
  show the Cactus runner and verified Shruti model as ready. Restart LISA
  after changing `.env`.
- **No microphone input:** allow microphone access in Windows Privacy settings
  and in the LISA app; check the visible mic indicator and unmute/resume from
  the dashboard or tray.
- **No spoken response:** check Windows speech settings and install an English
  or Hindi SAPI voice. Text commands and the dashboard remain available without
  speech output.
- **Tray/startup unavailable:** login startup is supported on Windows; use the
  tray's **Start at login** option and verify Windows startup-app settings.

## Automated and live voice tests

Run the automated suites from the repository root:

```powershell
Set-Location electron
npm test
Set-Location ..\backend
go test ./...
Set-Location ..\electron
node --check .\renderer.js
node --check .\main.cjs
node --check .\voice-runtime.cjs
node --check .\voice-core.js
git diff --check
```

Install and configure for a live test in PowerShell:

```powershell
Set-Location electron
npm run install:shruti
ollama pull qwen2.5:3b
npm start
```

In LISA, select Auto, Online, or Offline and choose a microphone; confirm the
meter responds, then speak **“Tell me a short greeting.”** Ask a follow-up and
repeat with Hindi and Hinglish. Speak
over an answer to test barge-in and queue cancellation. Test silence, background
music, quiet hours, do-not-disturb, task/reminder announcements, and pause/mute
from the dashboard and tray. Use **Measure now** while Ollama is responding to
capture GPU/VRAM use and review the latency readings. These device-dependent
checks must be completed on the target Windows laptop; automated and generated
audio tests alone do not verify its microphone, audible SAPI output, or
continuous two-way conversation.

## Permissions

Permission decisions are stored in SQLite at your OS user configuration
directory under `LISA/lisa.db`; set `LISA_DB_PATH` to override it. The
selected workspace is approved for reads and file creation/appending, and the
supported application allowlist can always be opened. Use `permissions` to
review saved policies. Approve an additional read-only folder with
`permission read add "C:\path\to\folder"` and revoke it with
`permission read remove "C:\path\to\folder"`. External folder access is
read-only; writes remain restricted to the selected workspace.

Every file deletion asks for confirmation and moves the file into recoverable
workspace trash. Run `trash` to see items and `restore <id>` to recover one.
Gmail and Google Calendar are available after OAuth setup and account
connection. Outlook, social messaging, SMS, and payment integrations are not
implemented yet. Transfers require mandatory authentication when a payment
integration is added, and permanent deletion is not exposed.
