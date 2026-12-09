# LISA Assistant

LISA is a local-first Windows desktop assistant with a Go command engine, an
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
- Offline Shruti transcription through the documented Cactus Windows runtime.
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
electron/      Electron app, Next.js/TypeScript UI, voice providers, installer
.env.example   Environment variable template
```

## Requirements

- Go 1.25 or newer for the backend.
- Node.js and npm for the Electron app.
- Windows for the complete desktop/voice workflow.
- Ollama and a tool-capable model for default natural-language commands.
- Shruti Hindi model and Cactus Windows x64 runner (installed by the voice setup script).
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
go run ./cmd/lisa
```

Choose a workspace explicitly when needed:

```powershell
go run ./cmd/lisa -workspace "C:\path\to\workspace"
```

The backend also supports JSON-lines mode for the Electron app:

```powershell
go run ./cmd/lisa -stdio
```

### Desktop app

```powershell
cd electron
npm install
npm start
```

The app starts the Go assistant as a private child process and does not expose a
network listener. By default, file commands use the `LISA` folder under the
Windows Documents directory. Use the Workspace control to select another folder.
The dashboard UI is rendered with the [`glowdots`](https://www.npmjs.com/package/glowdots)
GPU particle engine (vendored under `electron/vendor/glowdots` for the
sandboxed `file://` renderer).

## Voice setup

Install the documented Shruti Hindi runtime and model (both are SHA-256
verified by the installer):

```powershell
cd electron
npm run install:shruti
```

The installer downloads `cactus.exe` and `shruti.cact` into
`%APPDATA%\LISA\voice`. Optional settings in the repository root `.env`:

```text
LISA_SHRUTI_ENGINE=
LISA_SHRUTI_MODEL=
LISA_SHRUTI_THREADS=4
LISA_SHRUTI_TIMEOUT_SECONDS=120
LISA_SAPI_VOICE=
GEMINI_API_KEY=
GEMINI_LIVE_MODEL=gemini-3.8-live
LISA_VOICE_DEBUG=1
```

Cactus loads Shruti for each final utterance through the Windows CLI. The
installed Cactus 4.1.0 runner advertises `--audio-stream` for incremental
decoding from a WAV file; that is not a persistent microphone session. Its
`--audio-keywords` option takes a temporary file with one term per line. The
LISA provider accepts Cactus JSON result records only, so CLI status text cannot
be mistaken for a spoken command. A local silence probe returned JSON on stdout
and no stderr.

The Cactus native C API is the documented route for retaining a model handle,
but the current Windows installer ships only `cactus.exe` and `shruti.cact`;
LISA does not yet bundle or bind the native library. Model load time therefore
remains part of per-utterance CLI latency. The diagnostics panel reports total
Cactus process time and the runner's first-token/decode metrics when present.

## AI provider configuration

Set one of these provider modes:

```text
LISA_AI_PROVIDER=ollama
```

```text
LISA_AI_PROVIDER=openai
OPENAI_API_KEY=your-api-key
LISA_AI_MODEL=gpt-4o-mini
```

Optional settings include `LISA_AI_BASE_URL` and `LISA_AI_MODEL`.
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
6. Set `LISA_GOOGLE_CLIENT_ID` in `.env`.
7. Restart LISA, run `configure google`, then `connect google`.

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
Meta's WhatsApp Cloud API with `LISA_WHATSAPP_ACCESS_TOKEN`,
`LISA_WHATSAPP_PHONE_NUMBER_ID`, and the supported Graph API version. Configure
Twilio with `LISA_TWILIO_ACCOUNT_SID`, `LISA_TWILIO_AUTH_TOKEN`, and an
SMS-capable `LISA_TWILIO_FROM_NUMBER`. Keep credentials local; do not paste
them into chat or commit them.

Restart LISA, run `configure whatsapp` or `configure sms`, then verify with
`test whatsapp` or `test sms`. Ask LISA to send a message using an E.164
recipient number (for example `+14155552671`). It always shows the exact
recipient and message for confirmation before sending, even if a saved
permission allows that recipient. Only message people who have opted in.

This first messaging slice supports outbound text only. Inbound message reading,
media, and WhatsApp template messages need additional webhook/provider setup
and are not included yet. `integration emergency-stop on` blocks all connected
communication APIs.

## WhatsApp Desktop and Outlook automation

For personal WhatsApp, LISA can also drive the installed **WhatsApp Desktop**
app directly — no Meta developer account, access token, or business verification
is required. Install WhatsApp from the Microsoft Store, open it, and link your
account by scanning the QR code. Confirm you can read and send messages manually,
then restart LISA.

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

To print recognized Shruti/Gemini transcripts and spoken command dispatches in
the PowerShell terminal, set `LISA_VOICE_DEBUG=1` (or `true`) in the project `.env` and
restart LISA. It is off by default so private speech is not written to the
terminal. Renderer `console.info` messages may instead appear in Electron
DevTools.

The Diagnostics tab shares LISA's one microphone stream for its microphone
check and five-second recording. The recording bypasses VAD and wake gates,
can be played back, and can be transcribed by Shruti without sending the result
to command execution. Gemini's audio transport probe sends only 100 ms of
silence. Exported diagnostic JSON excludes transcript text, device names,
vocabulary, file paths, and credentials.

For live verification, install Shruti, start the desktop app, grant Windows
microphone permission, select the physical input device, then speak English,
Hindi, and Hinglish commands. Live hardware microphone verification must be
done on the target Windows device.

### Speech recognition benchmark

Create a JSON manifest with PCM WAV clips (16 kHz, mono, 16-bit) and reviewed
reference transcripts. Paths are relative to the manifest file:

```json
{
  "samples": [
    { "id": "hi-001", "wav": "clips/hi-001.wav", "language": "hi", "reference": "नोटपैड खोलो" },
    { "id": "mix-001", "wav": "clips/mix-001.wav", "language": "auto", "reference": "Chrome kholo" }
  ]
}
```

Run `npm run benchmark:voice -- path\to\manifest.json` from `electron`.
The JSON report includes per-clip latency, word error rate (WER), character
error rate (CER), and aggregate scores. Use a fixed clip set and report the
runtime/model version when comparing changes. No benchmark audio is included
in this repository, so no accuracy or latency result is claimed here.

## Contributors

- [Ashish Kumar Tiwari](https://github.com/tiwariaashish24)
- [Vivek Kumar Singh](https://github.com/vivekkumar0981)

## License

This project is licensed under the MIT License. See [LICENSE](LICENSE).
