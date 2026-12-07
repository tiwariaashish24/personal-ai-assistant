# JARVIS desktop voice assistant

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
`%LOCALAPPDATA%\JARVIS\SessionData` on Windows to keep it separate from the
roaming application data directory.
Offline speech transcripts and accepted spoken commands are printed to the
terminal that launched Electron; keep that terminal open to see them. Transcript
output is not written to a log file.
If JARVIS is already running from the system tray or Windows login, exit that
instance before `npm start`; the single-instance lock otherwise keeps the
background instance and its terminal output stays with its original launcher.

The app starts the Go assistant as a private JSON-lines child process. It does
not expose a network listener. File commands use the `JARVIS` folder in your
Documents directory by default; use **Workspace** to choose another folder.
Closing the dashboard hides it to the system tray; choose **Exit JARVIS** from
the tray menu to stop the assistant. The tray also controls microphone mute,
listening pause, and login startup. JARVIS is configured to start at Windows
login by default.

## Voice

The installer installs the CPU-optimized `whisper-cli.exe`,
`whisper-server.exe`, and multilingual Whisper Base model to
`%APPDATA%\JARVIS\voice` by default. Choose Small or both models when needed.
If a local Windows bundle is present in
the ignored repository `whisper\Release` and `whisper\models` folders, it uses
that bundle when it contains both `whisper-cli.exe` and `whisper-server.exe`;
otherwise it builds the pinned official whisper.cpp v1.9.6 source.
The source-build path requires CMake and Visual Studio Build Tools with the
**Desktop development with C++** workload.

```powershell
Set-Location electron
.\install-whisper.ps1
# Or install both selectable models (about 600 MiB total).
.\install-whisper.ps1 -Model Both
```

If PowerShell blocks the script, run it with a process-scoped policy override:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\install-whisper.ps1
```

The script is repeatable; use `.\install-whisper.ps1 -Model Small` to install
only Small, `-Model Both` for both, or `-Force` to rebuild and redownload the
requested model(s). The installer builds both the CLI and the persistent
server. JARVIS preloads
the selected model in `whisper-server.exe` and sends utterances to that worker,
avoiding a fresh model load for each command; if the worker is unavailable,
transcription falls back to `whisper-cli.exe`. Whisper uses four CPU threads by
default. Select Base or
Small in **Voice and communication settings**; Small is available after it is
installed. Set `JARVIS_WHISPER_MODEL=base|small`,
`JARVIS_WHISPER_BASE_MODEL`, `JARVIS_WHISPER_SMALL_MODEL`,
`JARVIS_WHISPER_THREADS`, and `JARVIS_WHISPER_GPU_LAYERS` in the
repository-root `.env` file to configure the
runtime (see [`.env.example`](../.env.example)). The model picker preference is
saved locally. English and Hindi can be explicitly selected; Auto and Hinglish
use Whisper language auto-detection by default so code-switched speech is not
forced to Hindi. Mixed-language accuracy still depends on the installed model.

CUDA builds are optional and require the NVIDIA CUDA Toolkit, a compatible
driver, and `nvcc` on `PATH`:

```powershell
.\install-whisper.ps1 -Cuda
```

Set `JARVIS_WHISPER_GPU_LAYERS` to a value from `1` to `32` to request GPU
offload; `0` leaves execution on CPU. Start conservatively on 4 GB GPUs and
adjust after checking the runtime diagnostics because model choice and other
GPU workloads affect available VRAM. A CUDA DLL being present does not prove
that a GPU was selected successfully.
The optional **Personal transcription vocabulary** setting adds up to 256
characters of user-approved names and technical terms to the local decoder
prompt; it is a hint, not a guarantee. Whisper's no-speech and non-speech token
filters are enabled; local VAD rejects silence and steady-tone input and
repeated or invalid transcripts are ignored. These filters reduce background
music and hallucinations but do not replace a real microphone test.

The AudioWorklet batches microphone samples into 20 ms frames with sequence and
sample offsets. Diagnostics report missing frames and clipping rather than
silently treating them as continuous audio. Use **Start dictation** for manual
dictation: it does not end on short pauses, shows preview-only partial text,
transcribes the full recording in overlapping chunks when stopped, and puts the
final text in the editable command field. Dictation never executes partial or
final text automatically; review it and press **Send**. A recording is limited
to 15 minutes to bound in-memory audio use. Speech onset pre-roll and
silence-ending post-roll can be adjusted in settings (100–1000 ms and
150–1500 ms, respectively). While JARVIS is in standby, system media playback
also requires a double-clap wake; media is ducked during speech and command
handling to improve the voice-to-music ratio. A wake does not make arbitrary
transcription text actionable: only a recognized command or question-shaped
request can be dispatched.

JARVIS speaks complete sentences as they arrive instead of waiting for the
whole answer. The sentence queue is bounded; overflow or SAPI errors are shown
without losing the on-screen response. Speaking stops and pending sentences are
cleared when the existing 180 ms barge-in detector recognizes an interruption.
The final response is not spoken a second time after streamed sentences.
Tool-call arguments are not spoken; a tool-result response is spoken after the
tool has completed and existing authorization/confirmation checks have passed.
JARVIS speaks through Windows SAPI. Install a Hindi speech voice in Windows
language settings if needed; set `JARVIS_SAPI_VOICE` to an exact voice name to
pin one.

Install Ollama and its smaller tool-capable model for a 16 GB RAM / 4 GB VRAM
system:

```powershell
winget install --id Ollama.Ollama --exact
ollama pull qwen2.5:3b
```

Ollama should be running locally at `http://127.0.0.1:11434`; if its tray
application is not running, start it with `ollama serve`. Ollama chooses GPU
offload based on available VRAM. Avoid loading other models concurrently when
memory is constrained.

Select English, Hindi, or Hinglish, choose an input device, grant microphone
access, and leave listening enabled. The input meter shows the current local
audio level. Command listening is active by default. Enable **Require two claps
to wake a voice session** to make JARVIS wait for a double clap before
transcribing; the orb turns gold when awake. The awake session persists without
an inactivity timeout. Say **“Bye”** or **“Goodbye”** to return to standby; the
microphone then listens only for another double clap.
JARVIS resumes command listening after its spoken response unless listening is
paused or the microphone is muted. Say **“stop listening”** or
**“सुनना बंद करो”** to pause. The
dashboard can be hidden while the tray and microphone remain active. JARVIS
uses local voice activity detection and local Whisper transcription; it does
not use Chromium's online speech recognition. Audio segments are held in memory
and transient WAV files are removed after transcription; raw recordings are not
retained by default. Offline transcription requires the configured executable
and model. Microphone and SAPI behavior still depends on Windows privacy
settings and installed voices. While speaking, JARVIS stops playback after
detecting 180 ms of sustained microphone speech (with browser echo cancellation
enabled), allowing you to interrupt without waiting for transcription to finish.
Utterances are buffered until a silence boundary (up to 30 seconds), then
transcribed from a temporary WAV file. No raw microphone recordings are retained
by default.

**Voice and communication settings** persist in the local JARVIS preferences:
context-aware completion suggestions, task/reminder speech, do-not-disturb,
quiet hours, and a suggestion cooldown. Quiet hours and do-not-disturb keep
completion and reminder updates visible but silent. Suggestions only ask
whether you want a relevant next step; they never execute an action. Sensitive
actions continue to use the existing permission and confirmation controls.

Use **Performance diagnostics → Measure now** for a one-time system CPU/RAM,
Electron-process, NVIDIA GPU/VRAM snapshot. It does not poll in the background.
Voice latency readings separate recording duration, preprocessing, Whisper
decoder time, total transcription, command routing, first AI text token, and
first SAPI speech-start where applicable. These readings are local and are not
uploaded.

The **Voice pipeline status** panel shows the selected microphone, AudioContext
state and sample rate, AudioWorklet frame count, captured duration, detected
frame gaps, clipping ratio, VAD settings and decisions, Whisper model and
acceleration availability, transcript state, clap-wake
decision, Go command status, and SAPI playback status. AudioContext is resumed
explicitly and capture fails visibly if no worklet frames arrive within three
seconds. The latest raw Whisper transcript is shown temporarily and cleared
after 15 seconds; transcripts are not written to diagnostic logs. Pipeline
errors are persisted locally to `voice-diagnostics.log` in Electron's user-data
directory, with a 1 MiB size cap.

The voice layer invokes the Go assistant's existing supported commands. It does
not interpret or run arbitrary shell commands.

### Reproducible transcription benchmark

Provide a local manifest with the same WAV recordings and human-verified
reference transcripts for every model:

```json
[
  { "id": "english-01", "audio": "audio/english-01.wav", "reference": "Open the calendar", "language": "en" },
  { "id": "hinglish-01", "audio": "audio/hinglish-01.wav", "reference": "Kal meeting schedule karo", "language": "auto" }
]
```

WAV files must be mono 16 kHz PCM and under 1 MiB per sample. Run from
`electron` after installing the models:

```powershell
npm run benchmark:voice -- .\samples\manifest.json --models=base,small
```

The JSON report includes per-sample and aggregate WER, CER, substitutions,
deletions, insertions, adjacent duplicate words, wall-clock latency, and
decoder time. Scores normalize case and Unicode (including combining marks);
WER tokenizes on letter/number runs, while CER includes normalized spaces.
Benchmark language groups separately and keep the manifest, audio, and
references identical when comparing changes. The repository does not include
labeled voice recordings, so no accuracy baseline or improvement is claimed.
The currently supported install script provides Base and Small only; Medium
quantized and Large-v3-turbo quantized models are not installed or benchmarked
by this checkout.

## Connected applications

The **Connections** panel lists configured and connected Google accounts and
provides **Connect**, **Disconnect**, **Configure**, and **Test connection**
actions. Configure a Google Desktop OAuth client by following
[backend Google integration setup](../backend/README.md#google-integrations).
OAuth happens in the system browser; JARVIS listens only on a temporary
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
start the Ollama service. JARVIS connects to its OpenAI-compatible API at
`http://127.0.0.1:11434/v1`.

To use OpenAI instead, set these variables before starting the desktop app (or
put them in a `.env` file in the repository root or `backend` directory):

```text
JARVIS_AI_PROVIDER=openai
OPENAI_API_KEY=your-api-key
JARVIS_AI_MODEL=gpt-4o-mini
```

Optional settings are `JARVIS_AI_PROVIDER=ollama|openai`,
`JARVIS_AI_BASE_URL`, and `JARVIS_AI_MODEL`. Keep API keys out of source control.
Conversation context stays in memory for the lifetime of the app; **Clear**
removes both the visible transcript and that context. AI actions are limited to
opening Chrome, VS Code, or Notepad; reading, creating, and appending files
inside the selected workspace; system information; and actions on explicitly
connected Google accounts. AI cannot run shell commands or delete files. A React
portfolio starter can be scaffolded inside the workspace as a cancellable
background task and opened directly in VS Code;
check **Background tasks** for completion, then run `npm install` in that folder
before starting its Vite development server.

Use `remind 10m take a break` or ask JARVIS to schedule a reminder. Background
tasks run concurrently with conversations, appear in **Background tasks**, and
can be cancelled from the dashboard or with `cancel task <id>`. Completion and
reminder notifications are spoken when the configured speech output is
available. Scheduled reminders and task history live in memory only and are
lost if JARVIS exits or Windows restarts.

## Troubleshooting

- **Voice is Offline:** check that both Whisper paths point to readable files,
  that `whisper-cli.exe` runs on this Windows version, and that the model is
  multilingual. Restart JARVIS after changing `.env`.
- **No microphone input:** allow microphone access in Windows Privacy settings
  and in the JARVIS app; check the visible mic indicator and unmute/resume from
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
.\install-whisper.ps1 -Model Both
$env:JARVIS_WHISPER_MODEL = "base"
$env:JARVIS_WHISPER_THREADS = "4"
$env:JARVIS_WHISPER_HINGLISH_LANGUAGE = "auto"
ollama pull qwen2.5:3b
npm start
```

In JARVIS, select the Base model and a microphone, confirm the meter responds,
clap twice, then say **“Tell me a short greeting.”** Ask a follow-up during the
awake window and confirm the first sentence is spoken before the answer finishes
appearing. Repeat with Hindi and Hinglish, then select Small and repeat. Speak
over an answer to test barge-in and queue cancellation. Test silence, background
music, quiet hours, do-not-disturb, task/reminder announcements, and pause/mute
from the dashboard and tray. Use **Measure now** while Ollama is responding to
capture GPU/VRAM use and review the latency readings. These device-dependent
checks must be completed on the target Windows laptop; automated and generated
audio tests alone do not verify its microphone, audible SAPI output, or
continuous two-way conversation.

## Permissions

Permission decisions are stored in SQLite at your OS user configuration
directory under `JARVIS/jarvis.db`; set `JARVIS_DB_PATH` to override it. The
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
