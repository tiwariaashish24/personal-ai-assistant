# JARVIS Assistant

JARVIS is a local-first Windows desktop assistant with a Go command engine, an
Electron HUD dashboard, offline voice transcription, speech output, and
optional AI/OpenAI-compatible integrations.

The assistant keeps destructive or external actions behind confirmation and
persistent permission rules, resolves common voice commands deterministically
without an LLM round-trip, and does not expose unrestricted shell execution by
default.

## Features

- Interactive CLI and JSON-lines process mode for desktop clients.
- Electron HUD dashboard with a `glowdots` GPU particle core, live telemetry
  badges (mic, command, permission), live transcript, task counters, a tabbed
  drawer (Console, Settings, Apps & Tasks, Diagnostics), background tasks,
  microphone controls, and system tray support.
- Double-clap wake sessions with a gold awake indicator, English/Hindi/Hinglish
  speech recognition, and a fast local intent layer for deterministic commands.
- Offline Whisper transcription using `whisper-cli` and a multilingual model.
- Windows SAPI speech responses with interruption and streaming playback.
- Natural-language commands through Ollama by default, or OpenAI/OpenAI-compatible
  APIs when configured, with a tool-calling loop.
- AI tool surface: application launch/discovery, window management, UI
  Automation (click, type, keys, scroll, OCR, clipboard), device control
  (volume, brightness, media, screenshot, lock/sleep, folders, web search,
  YouTube), advanced file operations, and permission-gated terminal commands
  with optional UAC elevation.
- Safe application launching for Chrome, Edge, Brave, Firefox, Opera, Vivaldi,
  VS Code, and Notepad, plus dynamic discovery of installed apps.
- User-requested HTTP(S) webpage navigation in the default or a selected supported browser.
- Workspace-safe file and folder listing/creation, read, append, move/copy/
  rename/search, and recoverable delete operations.
- Recoverable trash and restoration for deleted workspace files.
- Undoable desktop context tracking for follow-up commands like "open it",
  "close this", and "undo".
- Read-only permission rules for approved folders and persistent permission
  policies for AI tool categories.
- Background tasks, reminders, a dependency-aware command scheduler, cancellable
  work, and in-memory task history.
- Google OAuth integrations for Gmail and Google Calendar, including search,
  read, send/reply/forward/archive/trash, attachment downloads, event listing,
  and event management.
- Confirmation-gated outbound WhatsApp Cloud API and Twilio SMS text messages.
- WhatsApp Desktop and Outlook desktop automation through Windows UI
  Automation: open chats, read visible messages, send/reply with confirmation,
  send files, start calls, and announce incoming-message notifications.
- Persistent integration policies, per-recipient email rules, activity audit
  entries, and communication emergency stop.
- SQLite storage for permissions, accounts, reminders, and audit metadata.
- OS credential vault storage for OAuth tokens.

## Repository layout

```text
backend/       Go command engine, integrations, permissions, tasks, scheduler, and CLI
backend/internal/desktop/  Windows UI Automation client, discovery, and PowerShell helpers
backend/internal/engine/   Command engine, AI tools, fast intent, device control, scheduler
electron/      Electron desktop app, HUD renderer, voice runtime, glowdots vendor build
whisper/       Local Whisper binaries/models used by the installer, ignored by git
.env.example   Environment variable template
```

## Requirements

- Go 1.25 or newer for the backend.
- Node.js and npm for the Electron app.
- Windows for the complete desktop/voice workflow.
- Ollama and a tool-capable model for default natural-language commands.
- Whisper.cpp `whisper-cli.exe` plus a multilingual model for offline voice.
- Google Cloud OAuth credentials for Gmail/Calendar integrations.

## Setup

Clone the repository and copy the environment template:

```powershell
copy .env.example .env
```

Do not commit real OAuth credentials or API keys.

### Backend

Run the interactive assistant:

```powershell
cd backend
go run ./cmd/jarvis
```

Choose a workspace explicitly when needed:

```powershell
go run ./cmd/jarvis -workspace "C:\path\to\workspace"
```

The backend also supports JSON-lines mode for the Electron app:

```powershell
go run ./cmd/jarvis -stdio
```

### Desktop app

```powershell
cd electron
npm install
npm start
```

The app starts the Go assistant as a private child process and does not expose a
network listener. By default, file commands use the `JARVIS` folder under the
Windows Documents directory. Use the Workspace control to select another folder.
The dashboard UI is rendered with the [`glowdots`](https://www.npmjs.com/package/glowdots)
GPU particle engine (vendored under `electron/vendor/glowdots` for the
sandboxed `file://` renderer).

## Voice setup

Install the local Whisper runtime and model:

```powershell
cd electron
.\install-whisper.ps1
```

If PowerShell blocks the script:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\install-whisper.ps1
```

The installer uses `%APPDATA%\JARVIS\voice` by default and installs both
`whisper-cli.exe` and `whisper-server.exe`. JARVIS keeps the selected model
loaded in the server between utterances and falls back to the CLI if the server
is unavailable. The installer can rebuild the pinned whisper.cpp source when
no complete local bundle is present. Configure paths and CPU/GPU settings
through `.env`. CPU builds are the default; CUDA builds can be selected with
`.\install-whisper.ps1 -Cuda` when the NVIDIA CUDA Toolkit and `nvcc` are
installed. Set `JARVIS_WHISPER_GPU_LAYERS` from 1 to 32 to request GPU offload;
0 disables it. Start conservatively on 4 GB GPUs and check runtime diagnostics:

```text
JARVIS_WHISPER_PATH=
JARVIS_WHISPER_MODEL=
JARVIS_WHISPER_THREADS=4
JARVIS_WHISPER_GPU_LAYERS=0
JARVIS_SAPI_VOICE=
```

For natural-language commands, install Ollama and a tool-capable model:

```powershell
winget install --id Ollama.Ollama --exact
ollama pull qwen2.5:3b
ollama serve
```

JARVIS uses Ollama's OpenAI-compatible endpoint at
`http://127.0.0.1:11434/v1` by default.

## AI provider configuration

Set one of these provider modes:

```text
JARVIS_AI_PROVIDER=ollama
```

```text
JARVIS_AI_PROVIDER=openai
OPENAI_API_KEY=your-api-key
JARVIS_AI_MODEL=gpt-4o-mini
```

Optional settings include `JARVIS_AI_BASE_URL` and `JARVIS_AI_MODEL`.
Conversation history is held in memory for the process lifetime and can be
cleared from the desktop app.

Deterministic voice commands (app launch, window control, device control,
files, messaging shortcuts, chained and contextual commands) are handled by a
fast local intent layer in Go before any AI call, so common requests stay
instant and work even when the AI provider is offline.

AI actions are gated by permission policies per tool category
(`open_app`, `device_control`, `inspect_desktop`, `manage_apps`, `ui_automate`,
`file_operations`, `terminal_command`, `admin_elevation`, messaging, and
integrations). `permission grant-all` pre-approves all categories, and
`permission set <action> <resource|*> <allow|confirm|deny>` tunes individual
rules. The `audit` command shows recent permission decisions.

## Google integrations

To enable Gmail and Google Calendar:

1. Create a Google Cloud project.
2. Enable the Gmail API and Google Calendar API.
3. Configure the OAuth consent screen.
4. Create an OAuth client ID for a Desktop app.
5. Add test users while the consent screen is in testing.
6. Set `JARVIS_GOOGLE_CLIENT_ID` in `.env`.
7. Restart JARVIS, run `configure google`, then `connect google`.

Desktop OAuth uses a temporary loopback callback on `127.0.0.1`. Tokens and
refresh tokens are stored in the OS credential vault; SQLite stores account
metadata, permissions, and audit data.

Useful commands include:

```text
integrations
test google <email>
configure google
disconnect google <email>
integration permissions
integration permission <provider> <account|*> <action> <recipient|*> <allow|confirm|deny>
integration activity
integration emergency-stop on
integration emergency-stop off
```

Sensitive operations such as sending email to unknown recipients, modifying
messages or calendar events, downloading attachments, trashing mail, and
deleting events require confirmation unless an explicit persistent policy
allows them.

## WhatsApp and SMS

Copy the messaging keys from `.env.example` into the root `.env` file. Configure
Meta's WhatsApp Cloud API with `JARVIS_WHATSAPP_ACCESS_TOKEN`,
`JARVIS_WHATSAPP_PHONE_NUMBER_ID`, and the supported Graph API version. Configure
Twilio with `JARVIS_TWILIO_ACCOUNT_SID`, `JARVIS_TWILIO_AUTH_TOKEN`, and an
SMS-capable `JARVIS_TWILIO_FROM_NUMBER`. Keep credentials local; do not paste
them into chat or commit them.

Restart JARVIS, run `configure whatsapp` or `configure sms`, then verify with
`test whatsapp` or `test sms`. Ask JARVIS to send a message using an E.164
recipient number (for example `+14155552671`). It always shows the exact
recipient and message for confirmation before sending, even if a saved
permission allows that recipient. Only message people who have opted in.

This first messaging slice supports outbound text only. Inbound message reading,
media, and WhatsApp template messages need additional webhook/provider setup
and are not included yet. `integration emergency-stop on` blocks all connected
communication APIs.

## WhatsApp Desktop and Outlook automation

For personal WhatsApp, JARVIS can also drive the installed **WhatsApp Desktop**
app directly — no Meta developer account, access token, or business verification
is required. Install WhatsApp from the Microsoft Store, open it, and link your
account by scanning the QR code. Confirm you can read and send messages manually,
then restart JARVIS.

The backend controls the app window through Windows UI Automation
(`backend/internal/desktop/scripts/uia.ps1`, executed via `powershell.exe`).
Because WhatsApp Desktop is an Electron app with a limited accessibility tree,
these actions are best-effort and depend on the visible window contents.

Commands:

```text
whatsapp open                  Launch WhatsApp Desktop (or restore it from the tray)
whatsapp status                Show whether WhatsApp is running and its window state
whatsapp search <contact>      Open a chat by contact name
whatsapp read [limit]          Read visible messages in the open chat
whatsapp send <contact> <msg>  Send a message (always asks for confirmation)
whatsapp reply <msg>           Reply in the current chat (confirmation required)
whatsapp sendfile <contact> <path>  Send a document or image file (confirmation required)
whatsapp call [contact] [video]     Start a voice or video call (confirmation required)
whatsapp notifications         List unread WhatsApp conversations
```

Outlook desktop works the same way:

```text
outlook open|status|unread|read [limit]|search <query>
outlook compose <to> <subject> <body>   (confirmation required)
outlook reply <body>                    (confirmation required)
outlook notifications
```

A background watcher polls both apps about every 20 seconds for unread
conversations and queues announcements; the desktop app drains them with the
`notifications` command and speaks them aloud when message announcements are
enabled.

All desktop sends, replies, file transfers, and calls require confirmation and
are written to the integration audit log under the `whatsapp-desktop` and
`outlook` providers. Saved policies work too, for example:

```text
integration permission whatsapp-desktop * send_message Mom allow
integration permission outlook * send_message boss@example.com confirm
```

Reads and notifications are allowed by default but can be denied with
`deny`. `integration emergency-stop on` pauses desktop automation as well.

## Backend commands

The interactive assistant supports commands including:

- `help`
- `open`, `browse`, `list`, `mkdir`, `create`, `read`, `append`, `delete`
- `trash`, `restore <id>`
- `system`, `audit`
- `permissions`, `permission` (including `grant-all` and `set`)
- `integrations`, `connect`, `disconnect`, `configure`, `test`, `integration`
- `whatsapp`, `outlook`, `notifications`
- `tasks`, `cancel`, `remind`
- `stop` / `stop all` (emergency stop for running work)
- `exit`

Natural-language requests are routed to the AI provider, which can invoke the
tool set described above. Voice commands may also be chained ("... and then
...") and contextual ("open it", "close this", "undo", "scroll down").

Some supported Hindi commands include:

- `क्रोम खोलो`
- `सिस्टम जानकारी`
- `फाइल बनाओ <नाम> <टेक्स्ट>`
- `फाइल पढ़ो <नाम>`

Use `browse https://example.com` to open a link in the default browser, or
`browse edge https://example.com` to select Chrome, Edge, Brave, Firefox, Opera,
or Vivaldi. This opens a webpage only; page reading, clicking, and typing are
not yet supported.

Writes remain inside the selected workspace. Reading outside the workspace
requires explicit read-only folder approval. File deletion always requires
confirmation and moves files to recoverable workspace trash.

## Security model

- No unrestricted shell execution by default; `run_terminal_command` requires
  the `terminal_command` permission and `admin_elevation` requires a separate
  `admin_elevation` grant plus UAC consent.
- Application launching is limited to discovered/allowlisted apps.
- Device control, desktop inspection, UI automation, and app management are
  gated by their own permission categories.
- File writes stay inside the selected workspace; advanced file operations can
  additionally reach user folders only through permissioned paths.
- External folders can only receive read-only permission.
- File deletion, messaging sends, and desktop automation actions require
  confirmation unless a persistent policy allows them.
- Desktop automation only drives the visible WhatsApp/Outlook windows and never
  touches credentials, cookies, or app data stores.
- Unknown email recipients require confirmation.
- Persistent per-recipient email permissions can allow trusted contacts.
- Google OAuth tokens are stored in the OS credential vault, not SQLite.
- All configured communication APIs can be blocked with the integration emergency stop.
- Attachment downloads are limited to 25 MiB and remain workspace-bound.

## Testing

Run the backend tests:

```powershell
cd backend
go test ./...
```

Run the Electron voice tests:

```powershell
cd electron
npm test
```

For a live voice test, start the desktop app after Whisper and Ollama are
installed and running, grant microphone access, select automatic language
detection (or English, Hindi, or Hinglish), and clap twice to wake JARVIS.

## Contributors

- [Ashish Kumar Tiwari](https://github.com/tiwariaashish24)
- [Vivek Kumar Singh](https://github.com/vivekkumar0981)

## License

This project is licensed under the MIT License. See [LICENSE](LICENSE).
