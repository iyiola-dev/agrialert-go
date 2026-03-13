# AgriAlert — Multi-Agent Crop Intelligence System (Go + ADK)

A multi-agent system built with [Google ADK for Go](https://github.com/google/adk-go) where a farmer describes a crop problem in plain language and four specialized AI agents collaborate to produce an actionable report.

## Architecture

```
User Query
    │
    ▼
┌─────────────────────────┐
│  agrialert_orchestrator  │  ← Root ADK LLM Agent
│       (root_agent)       │     delegates via sub_agents
└──────────┬──────────────┘
           │  ADK sub_agents
  ┌────────┼────────┬──────────┐
  ▼        ▼        ▼          ▼
Diag    Treat    Market    Weather
Agent   Agent    Agent      Agent
  │        │        │          │
  └────────┼────────┼──────────┘
           ▼
  Synthesized Report
```

### Agents

| Agent       | Role                        | Persona                          |
|-------------|-----------------------------|----------------------------------|
| Diagnosis   | Identifies disease/pest     | Agricultural pathologist         |
| Treatment   | Recommends remedies         | Extension officer                |
| Market      | Estimates input costs (NGN) | Market analyst (Nigerian prices) |
| Weather     | Advises on timing           | Meteorological advisor           |

### What ADK gives us

- **`llmagent.New()`** — declared agents with names, models, instructions, and sub-agents
- **`sub_agents`** — native agent-to-agent delegation, no custom routing code
- **`session.InMemoryService()`** — built-in session and conversation state management
- **`runner.Runner`** — handles the event loop, agent transfers, and final response

## Prerequisites

- Go 1.24+
- A [Gemini API key](https://aistudio.google.com/apikey)

## Quick Start

```bash
# Clone
git clone https://github.com/YOUR_USERNAME/agrialert-go.git
cd agrialert-go

# Set API key
export GOOGLE_API_KEY="your-api-key-here"

# Run
go run .
```

Open http://localhost:8080 in your browser.

## Project Structure

```
agrialert-go/
├── main.go                 # HTTP server, ADK runner + session setup
├── agents/
│   └── agent.go            # Agent tree: root orchestrator + 4 specialists (ADK)
├── templates/
│   └── index.html          # Web UI with agent pipeline visualization
├── go.mod
└── go.sum
```

## Example Query

> My tomato leaves have yellow spots and are curling. The fruits have dark patches. I'm farming in Ilorin, Kwara State.
