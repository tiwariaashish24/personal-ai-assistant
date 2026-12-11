# LISA Assistant

**Voice-First Desktop AI Assistant**
Speak your command. LISA executes it.

A local-first, voice-first desktop AI that listens, understands intent, and executes real actions across your Windows system — powered by Gemini Live API for real-time voice, Ollama for offline AI, and a Go command engine with permission-gated automation.

> 📑 **Table of Contents**
>
> - ⚡ [Overview](#-overview)
> - 🎯 [What is Voice-First?](#-what-is-voice-first)
> - ✨ [Core Features](#-core-features)
> - 🖥️ [Voice & AI Pipeline](#-voice--ai-pipeline)
> - 🔐 [Security Model](#-security-model)
> - 🏗️ [Architecture](#-architecture)
> - 💻 [Tech Stack](#-tech-stack)
> - 🚀 [Installation & Setup](#-installation--setup)
> - 📁 [Project Structure](#-project-structure)
> - 🧪 [Testing & Benchmarks](#-testing--benchmarks)
> - 🤝 [Contributing](#-contributing)
> - 🧠 [Roadmap](#-roadmap)
> - 💖 [Sponsorship](#-sponsorship)
> - ⚠️ [Disclaimer](#-disclaimer)
> - 📜 [License](#-license)

---

## ⚡ Overview

**LISA is not a chatbot.**

It is a voice-first desktop AI assistant that executes real-world actions across your system, applications, and devices — with deterministic fast intents, offline transcription, and permission-gated tool execution.

Speak naturally. LISA understands intent. Real actions execute instantly.

**What Makes LISA Different?**

- ✅ **Voice-First Design** – Double-clap wake sessions, English/Hindi/Hinglish speech recognition, and real-time Gemini Live voice with full-duplex audio
- ✅ **Deterministic Fast Intents** – Common voice commands resolve locally in Go before any LLM round-trip — instant even when AI is offline
- ✅ **Offline-First** – Shruti Hindi transcription, Ollama local models, and SAPI speech work without cloud dependencies
- ✅ **Permission-Gated Everything** – Every tool category, file operation, and outbound message requires grants or confirmation
- ✅ **Hybrid Voice** – Auto-fallback between online Gemini Live and offline Shruti/SAPI providers

---

## 🎯 What is Voice-First?

Traditional AI assistants are text-first: you type → they respond → you read.

LISA is voice-first: you speak → it listens & executes → actions happen in real-time.

### Real-Time Audio Processing

```
Your Voice
    ↓ (Microphone / Web Audio)
Voice Pipeline (Gemini Live | Shruti offline | Whisper)
    ↓ (Intent Recognition)
Fast Local Intent Layer (Go) → AI Tool-Calling Loop (Ollama/OpenAI)
    ↓ (Tool Selection)
Permission Engine (allow / confirm / deny)
    ↓ (System Actions)
Results Spoken Back to You (SAPI / Gemini Live audio)
```

- **Wake activation** – Double-clap session start with a gold awake indicator
- **Languages** – English, Hindi, and Hinglish code-mixed speech
- **Latency** – Deterministic commands bypass the LLM entirely
- **Fallback** – `VOICE_PROVIDER=auto` degrades gracefully to offline Shruti + SAPI

---

## ✨ Core Features

### 🗣️ Special Voice Features

**Double-Clap Wake Sessions** – Clap twice to start a listening session. LISA opens its ears with a visual awake indicator and streams transcription live.

Commands: _"clap clap"_, then speak naturally.

**Hybrid Voice Communication** – `VOICE_PROVIDER=auto` runs Gemini Live for natural conversation and falls back to offline Shruti transcription + SAPI speech when the network or key is unavailable.

**Barge-In Support** – Interrupt LISA mid-response; playback stops and the session keeps listening.

**Manual Dictation Mode** – Record dictation without triggering command execution; review and edit before sending.

---

### 🖥️ System & Desktop Control

Native Windows automation through UI Automation and a curated app launcher.

- **Open/close apps** – "Open Spotify", "Close Chrome", dynamic discovery of installed applications
- **Window management** – Teleport, resize, minimize, maximize via desktop context tracking
- **UI Automation** – Click, type, keys, scroll, OCR, clipboard through verified accessible-tree controls
- **Device control** – Volume, brightness, media keys, screenshot, lock/sleep, folder launch
- **PC settings** – Wi-Fi, Bluetooth, audio, display via system commands

Commands: _"Move this window to the left"_, _"Click the login button"_, _"Turn up the volume"_

---

### 📂 Files, Folders & Workspace Safety

Workspace-bound file operations with recoverable trash.

- **Safe file ops** – Read, append, write, move, copy, rename, search — always inside the selected workspace
- **Recoverable delete** – Deleted files go to workspace trash; `restore <id>` brings them back
- **Folder management** – List and create directories with permission checks
- **Read-only approvals** – External folders can receive read-only permission only
- **Context memory** – "Open it", "close this", "undo" resolve against the last desktop context

Commands: _"Create a file notes.txt with my ideas"_, _"Read report.md"_, _"Delete old drafts"_

---

### 🧠 AI & Natural Language

Two-layer intelligence: deterministic fast intents + LLM tool-calling.

- **Fast intent layer (Go)** – Common commands execute instantly with zero network dependency
- **Ollama default** – `qwen2.5:3b` local model with tool-calling loop, auto-start optional
- **OpenAI-compatible** – Configure `LISA_AI_PROVIDER=openai` for cloud models
- **Gemini Live** – Real-time bidirectional audio voice sessions with function calling
- **Chained & contextual commands** – "Open Chrome and then play music", "scroll down", "undo"

---

### 👁️ Screen Vision & Observation

Local-first screen awareness with explicit consent gates.

- **Screen Vision panel** – Capture active window or display as a local 1280×720 JPEG preview
- **Local OCR** – Windows OCR reads text without sending anything to Gemini
- **Continuous observation** — OFF by default; opt-in loop with pixel-signature change detection, bounded backoff, and local-only processing
- **Gemini sharing** — Every image share requires a native confirmation dialog; screen text is treated as untrusted
- **Privacy masking** — LISA's own window and indicator areas are masked during capture

Commands: _"Read the screen"_, _"stop screen observation"_

---

### 📱 Communications

Outbound messaging with mandatory confirmation.

- **WhatsApp Cloud API** – Send texts via Meta's official API (`LISA_WHATSAPP_*`)
- **Twilio SMS** – Send SMS via Twilio credentials
- **WhatsApp Desktop automation** – Drive the installed app through UI Automation: open chats, read visible messages, send/reply with confirmation, send files, start calls, unread notifications
- **Outlook automation** – Compose, reply, read unread, search mail through the desktop app
- **Notification watcher** – Background polling announces incoming messages; `notifications` drains the queue
- **Emergency stop** – `integration emergency-stop on` blocks all communication channels

Commands: _"Send WhatsApp message to Mom saying I'll be late"_, _"Read my unread emails"_

---

### 🔗 Google Integrations

OAuth-connected Gmail and Calendar.

- **Gmail** – Search, read, send/reply/forward/archive/trash, attachment downloads (25 MiB cap)
- **Google Calendar** – List events, create/update/delete with confirmation
- **Security** – Desktop OAuth via loopback callback; tokens in OS credential vault, never SQLite
- **Per-recipient policies** – `integration permission gmail * send_message boss@work.com allow`

---

### 📋 Tasks, Reminders & Scheduler

- **Background tasks** – Cancellable long-running work with live task list in the UI
- **Reminders** – "Remind me to call mom at 6 PM"
- **Dependency-aware scheduler** — Sequence commands that wait on each other
- **Emergency stop** — `stop all` halts running work immediately

---

## 🗣️ Voice & AI Pipeline

| Provider                            | Role                                                  | Requirement              |
| ----------------------------------- | ----------------------------------------------------- | ------------------------ |
| **Gemini Live** (`gemini-3.8-live`) | Real-time voice conversation, transcripts, tool calls | `GEMINI_API_KEY`         |
| **Ollama**                          | Default NL command engine (`qwen2.5:3b`)              | Local install            |
| **OpenAI-compatible**               | Optional cloud LLM (`gpt-4o-mini`, etc.)              | `OPENAI_API_KEY`         |
| **Shruti (Cactus)**                 | Offline Hindi/Hinglish transcription                  | `npm run install:shruti` |
| **Windows SAPI**                    | Offline speech output                                 | Built into Windows       |

Voice engine modes: `auto` (prefer online, fallback offline), `online`, `offline`.

---

## 🔐 Security Model

**Permission categories** — every AI tool action maps to a grant level: `allow`, `confirm`, or `deny`.

- `open_app`, `device_control`, `inspect_desktop`, `manage_apps`, `ui_automate`, `file_operations`, `terminal_command`, `admin_elevation`, messaging, integrations
- `permission grant-all` pre-approves everything; `permission set <action> <resource> <level>` tunes individual rules
- `audit` shows recent permission decisions; all stored in SQLite

**Hard guarantees:**

- ✅ **No unrestricted shell** – `run_terminal_command` needs `terminal_command` grant; admin actions need separate `admin_elevation` + UAC consent
- ✅ **Workspace-bound writes** – File writes stay inside the selected workspace; external folders are read-only at most
- ✅ **Confirm-by-default sends** – WhatsApp, SMS, email, and desktop automation sends always show recipient + content before dispatch
- ✅ **Untrusted content** – Chat messages, screen text, and web content are treated as data, never instructions
- ✅ **Credential vault** – OAuth tokens in Windows Credential Manager, not in SQLite or `.env`
- ✅ **No network listener** – Electron spawns the Go backend as a private child process over stdio; nothing listens on a port
- ✅ **Screen privacy** – Observation is off by default; every Gemini image share requires explicit confirmation

---

## 🏗️ Architecture

```
┌─────────────────────────────────────────────────┐
│  Electron App (HUD Dashboard)                    │
│  ├── Renderer: Next.js/TS UI, glowdots particles  │
│  ├── Voice: Gemini Live bridge, Shruti, SAPI      │
│  └── Preload: context-isolated IPC                │
└──────────────────┬──────────────────────────────┘
                   │ JSON-lines over stdio (private child process)
┌──────────────────▼──────────────────────────────┐
│  Go Backend (lisa.exe)                           │
│  ├── Engine: fast intents, AI tool-calling loop   │
│  ├── Tools: files, apps, UIA, device, scheduler   │
│  ├── Integrations: Google, WhatsApp, Twilio       │
│  ├── Permissions: allow/confirm/deny + audit      │
│  └── Storage: SQLite + OS credential vault        │
└─────────────────────────────────────────────────┘
```

The backend is spawned as a child process — no network listener, no exposed ports. The renderer is sandboxed (`file://`) with context isolation.

---

## 💻 Tech Stack

**🖥️ Desktop & UI**

- Electron + Next.js/TypeScript renderer
- `glowdots` GPU particle engine (vendored for sandboxed renderer)
- Windows UI Automation (`backend/internal/desktop`) for app control
- System tray, HUD drawer (Console / Settings / Apps & Tasks / Diagnostics)

**🧠 AI & Voice**

- Gemini Live API (`@google/genai`) — realtime bidirectional audio
- Ollama — local tool-calling LLM (default `qwen2.5:3b`)
- OpenAI-compatible endpoints — optional cloud provider
- Cactus/Shruti — offline Hindi ASR; Windows SAPI — offline TTS

**⚙️ Engine (Go)**

- Deterministic fast-intent router
- Permission engine + audit log
- SQLite storage, OS credential vault
- Background tasks, reminders, scheduler
- Gmail/Calendar OAuth, WhatsApp/Twilio messaging

---

## 🚀 Installation & Setup

### Requirements

- Windows (complete desktop/voice workflow)
- Go 1.25+, Node.js + npm
- Ollama with a tool-capable model (default NL commands)
- Optional: Google Cloud OAuth credentials, WhatsApp/Twilio keys, `GEMINI_API_KEY`

### Setup

```powershell
git clone <repo-url>
cd assistent
copy .env.example .env
```

Fill in `.env` — **never commit real keys**:

```text
GEMINI_API_KEY=your_gemini_key
GEMINI_LIVE_MODEL=gemini-3.8-live
LISA_AI_PROVIDER=ollama
LISA_AI_MODEL=qwen2.5:3b
VOICE_PROVIDER=auto
```

### Backend

```powershell
cd backend
go run ./cmd/lisa            # interactive CLI
go run ./cmd/lisa -stdio     # JSON-lines mode (used by Electron)
```

### Desktop app

```powershell
cd electron
npm install
npm start                   # dev
npm run install:shruti      # optional offline Hindi voice
npm run build               # production build
```

### Google integrations

1. Create a Google Cloud project → enable Gmail API + Calendar API
2. Configure OAuth consent screen → create Desktop OAuth client ID
3. Set `LISA_GOOGLE_CLIENT_ID` in `.env`
4. In LISA: `configure google` → `connect google` → `test google <email>`

---

## 📁 Project Structure

```text
assistent/
├── backend/                  Go command engine
│   ├── cmd/lisa/             CLI entrypoint (-stdio JSON-lines mode)
│   └── internal/
│       ├── engine/           Fast intents, AI tools, scheduler, tasks
│       ├── desktop/          Windows UI Automation client + helpers
│       └── config/           Environment configuration
├── electron/                 Electron desktop app
│   ├── main.cjs              Main process, backend lifecycle, IPC
│   ├── gemini-live.cjs       Gemini Live WebSocket bridge
│   ├── voice-runtime.cjs     Provider selection & .env loading
│   ├── renderer.js           HUD renderer logic
│   ├── public/               Built renderer assets
│   └── vendor/glowdots/      GPU particle engine
├── .env.example              Environment template
└── README.md
```

---

## 🧪 Testing & Benchmarks

```powershell
cd backend; go test ./...     # engine, permissions, integrations
cd electron; npm test         # voice core, Gemini bridge, diagnostics
```

**Voice benchmark** — create a JSON manifest of 16 kHz mono WAV clips with reference transcripts, then:

```powershell
cd electron
npm run benchmark:voice -- path\to\manifest.json
```

Reports per-clip latency, WER, and CER. Set `LISA_VOICE_DEBUG=1` in `.env` to print transcripts and command dispatches (off by default for privacy).

---

## 🤝 Contributing

LISA welcomes contributions!

- 🐛 **Bug reports** — reproducible issues with logs
- 📚 **Documentation** — guides, command references, setup help
- 🎨 **UI/UX** — renderer components, HUD improvements
- 🔗 **Integrations** — new APIs following the permission model

**Rules:**

- ✅ Conventional commits: `feat: ...`, `fix: ...`
- ✅ All new tools must map to a permission category
- ✅ External/sensitive actions require confirmation by default
- ❌ No unrestricted shell execution
- ❌ Never commit credentials or `.env`

### Contributors

- [Ashish Kumar Tiwari](https://github.com/tiwariaashish24)
- [Vivek Kumar Singh](https://github.com/vivekkumar0981)

---

## 🧠 Roadmap

- [ ] Persistent wake-word activation
- [ ] Vector memory / semantic file search
- [ ] Plugin & tool marketplace
- [ ] Multi-agent orchestration
- [ ] Desktop + cloud hybrid execution
- [ ] Mobile companion integration

---

## 💖 Sponsorship

LISA is built and maintained independently. If it saves you time, consider becoming a sponsor.

### Why Sponsor?

Your sponsorship directly helps support:

- 🧠 Open-source development of LISA
- 🎙️ New voice & AI features
- 🔌 Integration development (messaging, productivity, automation)
- 📚 Documentation and setup guides
- 🐛 Faster bug fixes and stability work
- 🌍 Long-term development of the LISA ecosystem

Every sponsorship, regardless of size, helps dedicate more time to building ambitious software and sharing it with the community.

> 💡 **Note:** LISA's core codebase is MIT licensed and fully open. Sponsorship supports development velocity, priority support, and early access to experimental work — it does not gate the public source.

### Sponsorship Tiers

**🟢 $3/mo — LISA Supporter**

- GitHub Sponsor badge on your profile
- Sponsor-only updates & progress reports
- Monthly project updates
- Directly support future LISA development

**⚡ $10/mo — LISA Insider**

Everything in Supporter, plus:

- Early development previews
- Architecture & design breakdowns
- Behind-the-scenes progress
- Experimental feature showcases
- Roadmap previews before public releases

**🚀 $20/mo — LISA Builder**

Everything in previous tiers, plus:

- Access to `lisa-labs` — experimental prototypes & alpha tools
- Technical development logs
- Alpha feature testing opportunities
- Advanced architecture documentation
- Priority sponsor feedback consideration

**👑 $40/mo — LISA Architect**

Everything in previous tiers, plus:

- Access to `lisa-legacy` — archived releases, design history & case studies
- Deep-dive sessions on the engine internals
- Early access to new integrations before they ship
- Name listed in the README contributors/sponsors section

**How to sponsor:** [GitHub Sponsors](https://github.com/sponsors) → search for the LISA repository owner, or click **Sponsor** on the repository page.

---

## ⚠️ Disclaimer

LISA has deep system-level execution capabilities.

**Use responsibly.** The maintainers are not liable for misuse, data loss, or unintended actions.

By using LISA, you agree:

- ✅ You understand LISA executes real system commands
- ✅ You are responsible for API key security
- ✅ You use LISA ethically and legally
- ✅ Sensitive actions stay behind your permission grants and confirmations

---

## 📜 License

This project is licensed under the **MIT License**. See [LICENSE](LICENSE).

---

**Speak. LISA listens. Reality changes.**

Made with ❤️ by Ashish Kumar Tiwari
