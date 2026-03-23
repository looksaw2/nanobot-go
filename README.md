# nanobot-go

> A lightweight personal AI assistant written in Go — connects multiple messaging platforms to powerful LLM providers with a rich tool ecosystem.

---

## Features

- **Multi-provider** — Works with Anthropic, OpenAI, DeepSeek, Groq, Mistral, Gemini, Ollama, OpenRouter, and any OpenAI-compatible endpoint
- **Multi-channel** — Interactive CLI and Telegram bot, with a plugin-based channel architecture
- **Rich tool system** — File I/O, shell execution, web search & fetch, scheduled cron jobs, cross-channel messaging, and persistent memory
- **Session persistence** — Conversations are stored as JSONL files and replayed across sessions
- **Streaming** — Real-time token streaming for a responsive chat experience
- **Onboarding wizard** — First-run setup guides you through provider and model selection

---

## Quick Start

### Build

```bash
git clone <repo>
cd nanobot-go
go build -o nanobot ./cmd/nanobot
```

### First-time setup

```bash
./nanobot onboard
```

The wizard will ask you to choose a provider, enter your API key, pick a model, and optionally configure Telegram.

### Chat in the terminal

```bash
./nanobot agent
```

### Send a one-shot message

```bash
./nanobot agent -m "Summarise today's top AI news"
```

### Start the gateway (Telegram + future channels)

```bash
./nanobot gateway
```

---

## Commands

| Command | Description |
|---------|-------------|
| `nanobot onboard` | Interactive first-run setup |
| `nanobot agent` | Start an interactive CLI chat session |
| `nanobot agent -m "<msg>"` | Send a single message and exit |
| `nanobot gateway` | Run the multi-channel gateway server |
| `nanobot status` | Show current configuration and status |

**Global flags**

| Flag | Default | Description |
|------|---------|-------------|
| `--config` | `~/.nanobot/config.json` | Path to config file |
| `--workspace` | `~/.nanobot/workspace` | Path to workspace directory |
| `--verbose` | false | Enable verbose logging |

**In-chat commands**

| Command | Description |
|---------|-------------|
| `/new` | Clear the current session history |
| `/status` | Show uptime, model, message count |
| `/help` | List available commands |

---

## Configuration

The config file lives at `~/.nanobot/config.json`. A minimal example:

```json
{
  "providers": {
    "openai": { "apiKey": "sk-..." },
    "anthropic": { "apiKey": "sk-ant-..." },
    "ollama": { "apiBase": "http://localhost:11434/v1" }
  },
  "agents": {
    "defaults": {
      "provider": "openai",
      "model": "gpt-4o",
      "maxTokens": 8192,
      "temperature": 0.1,
      "maxToolIterations": 40
    }
  },
  "channels": {
    "telegram": {
      "enabled": true,
      "token": "BOT_TOKEN",
      "allowFrom": [123456789]
    }
  },
  "tools": {
    "exec": { "enable": true, "timeout": 60 },
    "web": {
      "search": { "provider": "bing", "apiKey": "...", "maxResults": 5 }
    }
  }
}
```

### Supported providers

| Key | Endpoint |
|-----|----------|
| `anthropic` | api.anthropic.com |
| `openai` | api.openai.com |
| `openrouter` | openrouter.ai |
| `deepseek` | api.deepseek.com |
| `groq` | api.groq.com |
| `mistral` | api.mistral.ai |
| `gemini` | generativelanguage.googleapis.com |
| `moonshot` | api.moonshot.cn |
| `siliconflow` | api.siliconflow.cn |
| `ollama` | localhost:11434 (local) |
| `custom` | Any OpenAI-compatible URL |

---

## Tools

The AI agent has access to the following built-in tools:

### Filesystem
| Tool | Description |
|------|-------------|
| `read_file` | Read file contents |
| `write_file` | Create or overwrite a file |
| `edit_file` | Replace a section within a file |
| `list_dir` | List directory contents |
| `glob_files` | Find files by pattern |
| `grep_files` | Search text across files |

### Execution
| Tool | Description |
|------|-------------|
| `exec` | Run a shell command with configurable timeout and working directory |

### Web
| Tool | Description |
|------|-------------|
| `web_search` | Search the web (Bing by default) |
| `web_fetch` | Fetch and parse a URL |

### Scheduling
| Tool | Description |
|------|-------------|
| `cron` | Schedule recurring or one-shot tasks |

### Messaging & Memory
| Tool | Description |
|------|-------------|
| `message` | Send a message to any channel |
| `save_memory` | Persist a fact to `MEMORY.md` |

---

## Workspace

On first run, the workspace directory is initialised with:

```
~/.nanobot/workspace/
├── sessions/       # Conversation history (JSONL, one file per channel/chat)
├── skills/         # Custom skill definitions loaded into the system prompt
├── media/          # Attachments and media storage
├── MEMORY.md       # Long-term facts loaded into every conversation
├── HISTORY.md      # Chronological event log
└── HEARTBEAT.md    # Recurring task checklist
```

Edit `MEMORY.md` directly to give the agent persistent facts about yourself, your projects, or your preferences. Files in `skills/` are automatically discovered and included in the system prompt.

---

## Architecture

```
User Input (CLI / Telegram / ...)
        │
        ▼
    Message Bus  (async, buffered)
        │
        ▼
   Agent Loop
    ├─ Load session history
    ├─ Build system prompt (MEMORY.md + skills + context)
    ├─ Call LLM provider  ──►  OpenAI-compatible HTTP API
    ├─ Parse tool calls
    ├─ Execute tools (registry dispatch)
    └─ Repeat until final answer  (max 40 iterations)
        │
        ▼
    Message Bus
        │
        ▼
User Response (CLI / Telegram / ...)
```

Key packages:

| Package | Role |
|---------|------|
| `cmd/nanobot` | CLI entry point (Cobra) |
| `internal/agent` | Core loop, system prompt builder, memory |
| `internal/bus` | Async inbound/outbound message queue |
| `internal/channels` | Channel interface + CLI and Telegram implementations |
| `internal/config` | Config schema and file I/O |
| `internal/provider` | OpenAI-compatible HTTP client with streaming |
| `internal/session` | Conversation persistence (JSONL) |
| `internal/tools` | Tool registry and built-in tool implementations |
| `internal/cron` | Scheduled job manager |

---

## Requirements

- Go 1.22+
- An API key for at least one supported LLM provider
- (Optional) A Telegram bot token for the Telegram channel

---

## License

MIT
