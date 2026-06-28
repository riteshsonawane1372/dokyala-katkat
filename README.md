# Dokyala Katkat — LLM Debate Arena

Watch two LLMs argue with each other in real-time. Give them a topic, press Start, and let them go at it until you tell them to stop.

> **Dokyala Katkat** (Marathi: डोक्याला कटकट) — "a headache / annoying the mind" — which is exactly what we're doing to these models.


---

## What it does

- Two LLM agents debate any topic you give them — one argues **For**, one argues **Against**
- Responses stream token-by-token in real time via WebSocket
- If you use a thinking model (e.g. `deepseek-r1`), the reasoning chain is shown in a collapsible block above each argument
- Works with **Ollama** (local, default), **OpenAI**, or any **OpenAI-compatible** API (LM Studio, vLLM, etc.)
- Each agent can use a **different model or provider** — e.g. pit GPT-4o against Llama 3 locally
- Stop the debate anytime with the Stop button

---

## Quick start

**Prerequisites:** Go 1.25+, [Ollama](https://ollama.com) running locally with a model pulled.

```bash
ollama pull llama3.2

git clone https://github.com/riteshsonawane1372/dokyala-katkat
cd dokyala-katkat

go run ./cmd/server
```

Open **http://localhost:8080**, type a topic, hit **Start**.

---

## Installation

```bash
# Build a binary
go build -o dokyala-katkat ./cmd/server

# Run
./dokyala-katkat

# Custom config or port
./dokyala-katkat -config config.yaml -port 9090
```

---

## Configuration

All settings live in `config.yaml`:

```yaml
server:
  port: 8080

agents:
  - name: "For"
    color: "#FF6B6B"
    role: "proponent"
    system_prompt: |
      You are arguing FOR the topic. Attack the opponent's last argument,
      then make one sharp point in support. Max 3 sentences.
    llm:
      provider: "ollama"
      model: "llama3.2"
      base_url: "http://localhost:11434"
      temperature: 0.9
      think: false        # set true for thinking models (see below)

  - name: "Against"
    color: "#4ECDC4"
    role: "opponent"
    system_prompt: |
      You are arguing AGAINST the topic. Expose the flaw in the opponent's
      last argument, then make one sharp counter-point. Max 3 sentences.
    llm:
      provider: "ollama"
      model: "llama3.2"
      base_url: "http://localhost:11434"
      temperature: 0.9
      think: false

debate:
  max_rounds: 20
```

### Supported providers

| `provider` | Notes |
|---|---|
| `ollama` | Default. Runs locally via [Ollama](https://ollama.com). Set `base_url` to your Ollama address. |
| `openai` | OpenAI API. Set `api_key`. |
| `openai-compatible` | LM Studio, vLLM, Groq, Together AI, etc. Set `base_url` and optionally `api_key`. |

### Pitting different models against each other

Each agent has its own `llm:` block, so they can use completely different providers and models:

```yaml
agents:
  - name: "For"
    llm:
      provider: "openai"
      model: "gpt-4o"
      api_key: "sk-..."

  - name: "Against"
    llm:
      provider: "ollama"
      model: "llama3.2"
      base_url: "http://localhost:11434"
```

---

## Thinking models

Models like `deepseek-r1` reason through their arguments before responding. Enable this to see the chain of thought in the UI — each response will have a collapsible **Reasoning** block you can expand.

```bash
ollama pull deepseek-r1:7b
```

```yaml
llm:
  provider: "ollama"
  model: "deepseek-r1:7b"
  think: true
```

The backend handles both Ollama's native `thinking` field and inline `<think>...</think>` tags, whichever the model uses.

---

## Project structure

```
.
├── cmd/server/main.go          CLI entry point, startup health checks
├── internal/
│   ├── config/config.go        YAML config loader
│   ├── llm/
│   │   ├── client.go           LLM client interface (StreamToken)
│   │   ├── ollama.go           Ollama streaming client
│   │   ├── openai.go           OpenAI-compatible streaming client
│   │   ├── think.go            <think> block parser for inline reasoning
│   │   └── factory.go          Instantiates the right client from config
│   ├── debate/debate.go        Agent-to-agent orchestration loop
│   └── api/server.go           HTTP server + WebSocket handler
├── ui/index.html               Single-file frontend
└── config.yaml                 Default configuration
```

### How it works

1. The server starts two agents from `config.yaml`
2. Browser connects via WebSocket
3. User submits a topic → backend starts the debate loop
4. **For** gets the topic and makes an opening argument
5. **Against** receives that argument and counters it
6. They alternate until the user presses Stop or `max_rounds` is reached
7. Each response streams token-by-token to the browser; thinking tokens show in a separate collapsible block

---

## UI / Frontend

Once the server is running, open **http://localhost:8080** in your browser. No install, no build step — it's a single HTML file served by the Go backend.

### Layout

```
┌─────────────────────────────────────────────────────────┐
│  Dokyala Katkat   Stress-testing LLMs one debate…   ●  │  ← header + WS status dot
├─────────────────────────────────────────────────────────┤
│  ● For  FOR  ollama/llama3.2    ● Against  AGAINST  …  │  ← agent badges
├─────────────────────────────────────────────────────────┤
│  [ Enter a debate topic…          ] ▶ Start  ■ Stop  ✕ │  ← topic input + controls
├──────────────────────────────────────────────────────────┤
│                                                          │
│  For · Round 1                                           │
│  ▶ Reasoning  (collapsible, only for thinking models)   │
│  ┌─────────────────────────────────┐                    │
│  │ AI will absolutely replace...   │  ← streaming bubble│
│  └─────────────────────────────────┘                    │
│                                        Against · Round 1 │
│                    ┌──────────────────────────────────┐  │
│                    │ That's a superficial reading...  │  │
│                    └──────────────────────────────────┘  │
│                                                          │
├─────────────────────────────────────────────────────────┤
│  ● Against is arguing… (round 2)                        │  ← status bar
└─────────────────────────────────────────────────────────┘
```

### Features

| Element | Description |
|---|---|
| **Connection dot** (top right) | Green = WebSocket connected; grey = disconnected (auto-reconnects) |
| **Agent badges** | Shows each agent's name, role (FOR / AGAINST), and which model it's using |
| **Topic input** | Type any topic and press Enter or **▶ Start** |
| **Stop button** | Stops the debate mid-stream without refreshing the page |
| **Clear (✕)** | Clears the chat feed, ready for a new topic |
| **Streaming bubbles** | Arguments appear token-by-token as they're generated — left = agent A, right = agent B |
| **Round tag** | Each bubble shows which round it belongs to |
| **Reasoning block** | For thinking models (`think: true`), a collapsible **▶ Reasoning** section appears above the response showing the chain of thought |
| **Status bar** | Live status: who is arguing, which round, or if the debate has ended |

The UI is mobile-responsive — works on phones and tablets too.

### Accessing remotely

If you run the server on a remote machine or in a container, pass `-port` and open the corresponding address:

```bash
./dokyala-katkat -port 9090
# then open http://<your-server-ip>:9090
```

---

## Flags

```
-config string   Path to config file (default: config.yaml)
-port   int      Override server port from config
```

---

