# Stenix — Lossless Shorthand for AI Agents

Full-stack monorepo containing:
1. **`gateway/`** — Self-hosted Go 1.27 layered MVC reverse proxy (`cmd/stenix`, `internal/{config,model,store,optimizer,pricing,stepcache,control,proxy}`) featuring KV-cache-safe deterministic JSON/HTML/code pruning, web safety scanning, hash-only repeat-step & cache-break detection, multi-provider routing (OpenAI, Anthropic, Gemini, OpenRouter, vLLM), optional local `llama-server` semantic folding, and embedded SQLite WAL control plane (`:8080` proxy, `:9090` API).
2. **`ui/`** — Next.js 15 + TypeScript + Tailwind CSS + shadcn/ui landing page, payload sandbox, ROI calculator, and live Control Plane dashboard (`lib/`, `components/dashboard/`, `app/dashboard/` on `:3000`).

### Documentation
- **[Client Guide (Plain English & 5-Min Setup)](docs/CLIENT_GUIDE.md)** — Zero-jargon explanation, request picture, dashboard cheat sheet, and rollout steps.
- **[Business & Product Overview](docs/BUSINESS_OVERVIEW.md)** — Non-technical business impact, target niches, competitor comparison, commercial pricing, pros/cons.
- **[Technical Architecture & Ops Guide](docs/TECHNICAL_GUIDE.md)** — Refactored MVC layout, Mermaid architecture/sequence diagrams, pipeline internals, HTTP APIs, env vars, and verification.

---

## 1. Start the Go Gateway (`gateway/`)

```bash
cd gateway
docker compose up -d --build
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

```bash
cd ui
npm install
npm run dev
```

- **Landing Page & Sandbox:** `http://localhost:3000`
- **Live Control Plane Dashboard:** `http://localhost:3000/dashboard`

---

## 3. Security, Canary, Selector & Safety Configuration

- **Safe Defaults:** Starts in **`STENIX_MODE=shadow`** (read-only audit, zero payload mutation), **`STENIX_FOLD=false`** (no 1 GB model download required on startup; set `STENIX_FOLD=true` and `SKIP_MODEL_DOWNLOAD=false` to enable local `Qwen2.5-1.5B` folding), and **`PROXY_BIND_IP=127.0.0.1`** (loopback-only bind).
- **`STENIX_GATEWAY_KEY`** & **`STENIX_UI_ORIGIN`**: Set `STENIX_GATEWAY_KEY` when binding non-loopback with provider keys; clients authenticate via `X-Stenix-Key` (stripped before upstream). `STENIX_UI_ORIGIN` restricts Control Plane CORS (default `http://localhost:3000`).
- **`STENIX_SAFE`** (`off` | `flag` | `sanitize`, default `flag`):
  - `flag` scans HTML/JSON/text outputs and records counts without dropping hidden DOM subtrees.
  - `sanitize` drops hidden subtrees (`hidden`, inline `display:none`, `visibility:hidden`, `opacity:0`, `font-size:0`, `color:transparent`, `transform:scale(0)`, `max-height:0;overflow:hidden`, off-screen positioning), strips invisible Unicode characters, and neutralizes flagged instruction phrases.
- **`STENIX_UNTRUSTED_LABEL`** (`false` | `true`, default `false`): Wraps tool outputs in deterministic `<untrusted_web_content>...</untrusted_web_content>` tags (escaping any inner closing tag).
- **`STENIX_DROP_ARIA_HIDDEN`** (`false` | `true`, default `false`): Opt-in to treat `aria-hidden="true"` elements as hidden (kept by default so visible carousels/duplicate icons aren't dropped).
- **`STENIX_KEEP_ATTRS`** (comma-separated, e.g. `data-testid,class`): Optional selector-safe attributes retained alongside the built-in interactive whitelist (all retained attributes are safety-scanned).
- **`STENIX_STEP_CACHE`** (`true` | `false`, default `true`): Session-scoped (`X-Stenix-Session` / API key hash) SHA-256 canonical workflow hashing (`tool_call_id`-normalized) + top-3 KV-cache-break detectors (`system_drift`, `tools_drift`, `prefix_mutation`).
- **`STENIX_CANARY_PCT`** (`0`–`100`, default `0`): Deterministic per-task canary rollout using `X-Stenix-Task` header + `POST /api/outcome` (`{"task_id","success"}`) with Wilson 95% CI rollback detection and `GET /api/report?format=json|csv` export.

### Privacy & Known Limits
- **Privacy (Counts Only):** SQLite (`stenix.db`) stores **counts, hashed task/session IDs, and byte/token/estimated-USD metrics only**—never page text, prompts, or completions. Safety counters deduplicate repeated tool outputs across turns so dashboards report **unique pages with findings**.
- **Estimated Savings:** Pruning dollar savings are **estimated** using observed cache-mix blended rates (`input*(1-h) + cachedRead*h`) and byte ratios; validate final savings by replaying identical traces in `shadow` vs `active` and comparing provider-billed costs.
- **CSS Visibility:** Stenix never sees computed CSS (`<style>` and external stylesheets are stripped). Class-based hiding, white-on-white text, `filter:opacity(0)`, and stylesheet-only off-screen positioning are not detected—only inline `style`, `hidden`, and (when opted in) `aria-hidden`.
- **Heuristic Detection:** Phrase detection reduces risk rather than guaranteeing prompt-injection immunity. Keep `flag` as the default and benchmark task success before enabling `sanitize` in production.
- **Untrusted Wrapper:** `<untrusted_web_content>` instructs the model to treat tool output as data, not instructions; it does not enforce instruction hierarchy at the weights level.
