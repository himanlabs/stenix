# Steno — Lossless Shorthand for AI Agents

Full-stack monorepo containing:
1. **`gateway/`** — Self-hosted Go reverse proxy, KV-cache-safe deterministic JSON/HTML/code pruner, multi-provider router (OpenAI, Anthropic, Gemini, OpenRouter, vLLM), chunked local `llama-server` semantic folder, and embedded SQLite WAL control plane (`:8080` proxy, `:9090` API).
2. **`ui/`** — Next.js 15 + TypeScript + Tailwind CSS + shadcn/ui landing page, payload sandbox, ROI calculator, and live Control Plane dashboard (`:3000` & `:3000/dashboard`).
3. **`docs/`** — Architecture overview, codebase analysis, and product documentation.

---

## Repository Structure

```text
.
├── .github/workflows/   # CI checks for Go gateway and Next.js UI
├── docs/                # Architecture & product documentation
├── gateway/             # Go reverse proxy, optimizer, semantic folder, SQLite control plane
│   ├── .env.example     # Gateway environment template
│   ├── Dockerfile
│   └── docker-compose.yml
└── ui/                  # Next.js 15 landing page & Control Plane dashboard
    └── .env.example     # UI environment template
```

---

## 1. Start the Go Gateway (`gateway/`)

Copy the environment template and adjust values as needed:

```bash
cd gateway
cp .env.example .env
docker compose up -d --build
```

To run the gateway locally without Docker:

```bash
cd gateway
go test ./...
go run .
```

- **Default Proxy Endpoint (uses `UPSTREAM_URL`):** `http://localhost:8080/v1/chat/completions`
- **Multi-Provider Routes (simultaneous):**
  - OpenAI: `http://localhost:8080/openai/v1` (Chat Completions & `/v1/responses`)
  - Anthropic: `http://localhost:8080/anthropic` (`/v1/messages`)
  - Google Gemini: `http://localhost:8080/gemini` (`/v1beta/...` or `/v1beta/openai`)
  - OpenRouter: `http://localhost:8080/openrouter/v1`
- **Health & Readiness:** `http://localhost:8080/healthz`, `http://localhost:8080/readyz`
- **Control Plane API:** `http://localhost:9090/api/stats`

## 2. Start the Next.js UI & Live Dashboard (`ui/`)

Copy the environment template and install dependencies:

```bash
cd ui
cp .env.example .env.local
npm install
npm run dev
```

- **Landing Page & Sandbox:** `http://localhost:3000`
- **Live Control Plane Dashboard:** `http://localhost:3000/dashboard`
