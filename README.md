# Stenix — Lossless Shorthand for AI Agents

Full-stack monorepo containing:
1. **`gateway/`** — Self-hosted Go reverse proxy, KV-cache-safe deterministic JSON/HTML/code pruner, web safety scanner, hash-only repeat-step tracker, multi-provider router (OpenAI, Anthropic, Gemini, OpenRouter, vLLM), chunked local `llama-server` semantic folder, and embedded SQLite WAL control plane (`:8080` proxy, `:9090` API).
2. **`ui/`** — Next.js 15 + TypeScript + Tailwind CSS + shadcn/ui landing page, payload sandbox, ROI calculator, and live Control Plane dashboard (`:3000` & `:3000/dashboard`).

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

## 3. Web Safety & Repeat-Step Configuration

- **`STENIX_SAFE`** (`off` | `flag` | `sanitize`, default `flag`):
  - `flag` scans HTML/JSON/text outputs and records counts without dropping hidden DOM subtrees.
  - `sanitize` drops hidden subtrees (`hidden`, inline `display:none`, `visibility:hidden`, `opacity:0`, `font-size:0`, off-screen positioning), strips invisible Unicode characters, and neutralizes flagged instruction phrases.
- **`STENIX_UNTRUSTED_LABEL`** (`false` | `true`, default `false`): Wraps tool outputs in deterministic `<untrusted_web_content>...</untrusted_web_content>` tags (escaping any inner closing tag).
- **`STENIX_DROP_ARIA_HIDDEN`** (`false` | `true`, default `false`): Opt-in to treat `aria-hidden="true"` elements as hidden (kept by default so visible carousels/duplicate icons aren't dropped).
- **`STENIX_STEP_CACHE`** (`true` | `false`, default `true`): Computes bounded SHA-256 canonical workflow hashes (`tool_call_id`-normalized) to measure repeat-step savings potential without storing prompts or completions.

### Privacy & Known Limits
- **Privacy (Counts Only):** SQLite (`stenix.db`) stores **counts and byte/token/USD metrics only**—never page text, prompts, or completions. Safety counters deduplicate repeated tool outputs across turns so dashboards report **unique pages with findings**.
- **CSS Visibility:** Stenix never sees computed CSS (`<style>` and external stylesheets are stripped). Class-based hiding, white-on-white text, and stylesheet-only off-screen positioning are not detected—only inline `style`, `hidden`, and (when opted in) `aria-hidden`.
- **Heuristic Detection:** Phrase detection reduces risk rather than guaranteeing prompt-injection immunity. Keep `flag` as the default and benchmark task success before enabling `sanitize` in production.
- **Untrusted Wrapper:** `<untrusted_web_content>` instructs the model to treat tool output as data, not instructions; it does not enforce instruction hierarchy at the weights level.
