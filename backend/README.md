# LISA command assistant

Run the interactive assistant from this directory:

```powershell
go run ./cmd/lisa
```

Use `-workspace <directory>` to choose where file commands may operate. The
assistant supports `help`, `open`, `browse`, `list`, `mkdir`, `create`, `read`, `append`, `delete`,
`system`, `permissions`, `permission`, `trash`, `restore`, `integrations`,
`connect`, `disconnect`, `configure`, `test`, `integration`, `tasks`, `cancel`,
`remind`, and `exit`. Writes
stay inside the workspace; reading another folder requires explicit approval.
Browser navigation supports Chrome, Edge, Brave, Firefox, Opera, and Vivaldi;
VS Code and Notepad are also allowlisted. Arbitrary shell commands are not
supported.
Use `browse https://example.com` to use the default browser or
`browse edge https://example.com` to choose a browser. Page-aware browser
requests dynamically start and discover Playwright MCP tools when available.
Browser page content requires per-request disclosure approval before it is
returned to a non-local AI provider. The browser automation permission and
confirmation checks still apply; file uploads remain blocked by the MCP bridge.

The Electron desktop app connects over the assistant's `-stdio` JSON-lines mode.
Some common Hindi commands are supported, including `क्रोम खोलो`,
`सिस्टम जानकारी`, `फाइल बनाओ <नाम> <टेक्स्ट>`, and `फाइल पढ़ो <नाम>`.

Run the engine tests with `go test ./...`.

Natural-language requests are sent to Ollama by default using its
OpenAI-compatible endpoint at `http://127.0.0.1:11434/v1`; install Ollama and
the tool-capable `qwen2.5:3b` model to enable AI. This smaller default is
intended to leave memory and GPU headroom on 16 GB systems with 4 GB VRAM. To
use OpenAI, set
`LISA_AI_PROVIDER=openai` and `OPENAI_API_KEY`. `LISA_AI_BASE_URL` and
`LISA_AI_MODEL` are optional provider settings. These can be set as environment
variables or in a `.env` file in the repository root or this directory. Set
`LISA_OLLAMA_EMBEDDING_MODEL` to opt into local semantic document search with
an already-installed Ollama embedding model. When unset, document indexing uses
local keyword search. LISA does not download embedding models automatically;
embedding errors fall back to keyword search. The
Electron desktop streams assistant text from OpenAI-compatible providers when
they support streaming responses; tool execution and confirmation checks remain
in the Go engine.

Clear multi-step requests can use the structured task planner. By default it
follows `LISA_AI_PROVIDER` (Ollama keeps planning local). Set
`LISA_AGENT_PLANNER_PROVIDER=gemini` to use Gemini Function Calling for plan
creation, and configure `GEMINI_API_KEY` plus `LISA_GEMINI_PLANNER_MODEL`.
Gemini receives the user's planning request and the registered tool schemas;
screen captures, file contents, and tool outputs are not included in that plan
request. Every proposed step is validated against the tool registry and still
passes through the existing permission and confirmation checks. The dashboard
stores only plan step IDs, tool names, dependencies, status, and redacted
execution evidence, not arguments or returned content.

Plans can pass a bounded result into a later step with `{{step_id.output}}` in
the `body`, `content`, `message`, or `text` argument. The producer must be a
direct dependency and must finish with `verified` or `observed` evidence. LISA
resolves the reference locally, limits the source output to 4 KiB, and validates
the resulting arguments against the selected tool schema before execution.
Resolved values are not persisted or sent back to Gemini or Ollama.

When a step needs confirmation, the task remains in `waiting_for_approval`.
Approving it verifies that the same registered tool is still selected, runs it
once, records its evidence, and resumes the remaining dependency graph. The
dashboard can cancel a waiting task. A restart marks an approval wait
interrupted and requires a fresh confirmation; it never replays the plan.
Alternative-tool replanning is bounded to three steps per plan and applies only
when a tool is known not to have started (for example, an open circuit or a
failed health check). Read-only steps may retry up to two times for transient
network or deadline errors, with cancellable 100 ms and 200 ms exponential
backoff. Mutating/external action errors and failed postconditions are never
retried or replanned automatically.

AI chat history is held in memory for the process lifetime and can be cleared
through the desktop app. Function calls are restricted to the supported
applications, workspace-safe file reads/creates/appends, system information,
and actions on explicitly connected Google accounts; arbitrary shell commands
and AI file deletion are not supported.
The AI can also scaffold a React/Vite portfolio project inside the workspace
and open that folder in VS Code; dependencies are installed separately with
`npm install`.
After Google OAuth connection, it can search/read Gmail, send/reply/forward/
archive/trash messages, download attachments into the workspace, and manage
Google Calendar events. It can also send outbound text through WhatsApp Cloud
API and Twilio SMS after their credentials are configured. Every WhatsApp/SMS
send requires confirmation showing the recipient and message. Only message
recipients who have opted in. Incoming messages and media are not implemented.

Configure WhatsApp with `LISA_WHATSAPP_ACCESS_TOKEN`,
`LISA_WHATSAPP_PHONE_NUMBER_ID`, and `LISA_WHATSAPP_API_VERSION` in the
root `.env`; configure Twilio with `LISA_TWILIO_ACCOUNT_SID`,
`LISA_TWILIO_AUTH_TOKEN`, and `LISA_TWILIO_FROM_NUMBER`. Use
`configure whatsapp`, `configure sms`, `test whatsapp`, and `test sms`.

Permission policies persist in SQLite under the OS user configuration directory
in `LISA/lisa.db`; set `LISA_DB_PATH` to override it. The selected
workspace is approved for reading, creating, and appending files. Add or revoke
read-only folder access with
`permission read add "<absolute folder>"` and
`permission read remove "<absolute folder>"`; inspect policies with
`permissions`. File deletion always requires confirmation and moves files to
recoverable trash; use `trash` and `restore <id>` to recover them.

The task dashboard's verification badge distinguishes `verified` local or UI
postconditions, `accepted` provider receipts (not delivery), `observed`
read-only results, and `unverified` actions without an independent checker.
Workspace create/append operations, WhatsApp text sends, media session state,
Gmail send/reply/forward/archive/trash actions, and Google/WhatsApp Cloud API
receipts have specific evidence adapters. Advanced file move/copy operations
check source and destination state; copies compare an in-memory digest up to
64 MiB and reject an existing destination instead of overwriting it. These
operations honor cancellation and reject paths that escape allowed roots
through symbolic links. Gmail readback requests selected
message metadata only and runs only when saved Gmail read permission allows it;
otherwise a send is reported as provider-accepted with metadata unverified.
Playwright browser navigation is verified by reading the active URL after the
action; other dynamic browser actions remain unverified without an action
specific readback adapter.
Window launch, close, minimize, maximize, restore, and focus actions use a
post-action Windows window-list check. Other desktop and MCP actions remain
unverified unless their adapter returns verifiable evidence. Verification
summaries do not retain file contents, message bodies, or message headers.

Schedule reminders with `remind 10m take a break`, list active and recent work
with `tasks`, and cancel active work with `cancel task <id>`. Tasks use
cancellable Go contexts and bounded timeouts. Reminder schedules and legacy
background task state remain in memory and are cleared when the assistant exits.
Command lifecycle and agent plan history are persisted in the configured SQLite
database and shown in the Apps & Tasks dashboard; command text is hashed and
plan arguments and returned tool content are not stored.

## Google integrations

Copy the root `.env.example` to `.env`, then set `LISA_GOOGLE_CLIENT_ID`.
Create a Google Cloud project, enable Gmail API and Google Calendar API, set up
the OAuth consent screen, and create an OAuth client ID for a **Desktop app**.
Add your Google account as a test user while the consent screen is in testing.
Desktop OAuth uses a temporary loopback callback on `127.0.0.1`; do not add a
public redirect URL. Restart LISA, run `configure google`, then `connect
google` and approve the requested account scopes.

Requested scopes:

- `openid` and `userinfo.email` identify the connected account.
- `gmail.modify` reads, searches, archives, and trashes mail.
- `gmail.send` sends, replies to, and forwards messages.
- `calendar.events` lists and manages events on the primary calendar.

Google can require verification for Gmail scopes before accounts outside the
configured test-user list can connect. Tokens and refresh tokens are stored in
the operating system credential vault (Windows Credential Manager, macOS
Keychain, or the Linux Secret Service); SQLite stores account metadata,
permissions, and an audit trail, not OAuth tokens. Automatic refresh persists
rotated tokens back to the credential vault. `disconnect google <email>`
removes LISA's local token and permissions; it does not revoke the OAuth grant
at Google, which can separately be removed from the Google Account security
page.

Use `integrations`, `test google <email>`, and `configure google` to manage the
connection. `integration permission <provider> <account|*> <action>
<recipient|*> <allow|confirm|deny>` manages persistent policies; for example,
trust a contact with
`integration permission google me@example.com send_email friend@example.com allow`.
Unknown email recipients require confirmation. Wildcard permissions do not
silently trust outbound email recipients. `integration activity` lists recent
operations without recording message bodies. Use `integration emergency-stop on`
to block Google communication APIs immediately; `integration emergency-stop off`
requires confirmation to resume.
Attachment downloads require confirmation by default; an account-scoped
`download_attachment` allow policy enables automatic downloads within the 25 MiB
limit and selected workspace.

Outlook, Telegram, Discord, LinkedIn, and X are not implemented in this phase
and are not simulated. Email forwarding currently forwards message text and
headers; provider attachments are not copied.
Transfers still require mandatory authentication and a payment integration;
permanent file deletion is not exposed.
