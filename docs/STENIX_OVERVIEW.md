# Stenix — Complete Business & Technical Product Overview

> **Product:** Stenix ("Lossless Shorthand for Autonomous AI Agents")  
> **Repository:** `stenix` (`gateway/` + `ui/`)  
> **Audience:** Founders, Product/Finance/Sales Leaders (Part I) & Software/Platform/Security Engineers (Part II–III)

---

## Executive Summary (At a Glance)

**Stenix** is a self-hosted AI inference gateway that sits transparently between autonomous AI agents and Large Language Model (LLM) providers (**OpenAI, Anthropic, Google Gemini, OpenRouter**, and OpenAI-compatible endpoints). It shrinks bloated multi-turn agent prompts before they are billed by upstream LLM providers—cutting input token spend and speeding up responses **without requiring changes to agent logic or sacrificing accuracy**.

| Dimension | Summary |
| :--- | :--- |
| **What It Is** | High-speed Go reverse proxy (`:8080`) + optional local `llama-server` CPU sidecar (`:9931`) + embedded SQLite WAL telemetry control plane (`:9090`) + Next.js 15 web app & live dashboard (`:3000`). |
| **Integration Effort** | **Zero code rewrite** — point an agent's SDK base URL (`OPENAI_BASE_URL`, `ANTHROPIC_BASE_URL`, etc.) at Stenix. |
| **How It Saves Money** | 1. **Deterministic Pruning (`<1 ms`):** Strips HTML boilerplate, empty JSON fields, and trailing whitespace.<br>2. **KV-Cache Prefix Locking:** Keeps historical turns byte-immutable so OpenAI/Anthropic/Gemini prompt caches hit.<br>3. **Chunked Semantic Folding (Optional):** Summarizes stale conversation chunks locally using `Qwen2.5-1.5B-Instruct`. |
| **Safety & Evaluation** | Read-only **Shadow Mode (`STENIX_MODE=shadow`)** measures exact savings on live traffic without altering payloads; built-in **fail-open circuit breakers** guarantee uptime. |
| **Data Privacy** | Runs 100% inside the customer's VPC (`docker compose up`). Only non-sensitive request metadata (bytes, token counts, costs, latency) is stored locally in SQLite—**no prompt or completion text is persisted**. |

---

## Part I: Non-Technical & Business Guide

### 1. The Business Problem: Why Autonomous AI Agents Are So Expensive

A normal single-question chatbot sends one prompt and receives one reply. An **autonomous AI agent** (such as a browser QA bot, coding assistant, or CRM copilot) works in a loop—taking 10 to 25+ steps to finish one task.

Because LLM APIs are **stateless**, every time the agent takes a new step, it must resend **the entire conversation history from step 1**:
- Every system instruction and tool definition
- Every webpage screenshot/HTML dump, database record, or file it read earlier
- Every previous answer the AI gave

Think of it like calling a consultant 20 times in a row and mailing them an increasingly heavy stack of every previous phone transcript and raw filing cabinet printout before saying your next sentence.

This creates **three major business problems**:
1. **Payload Bloat (Paying for Junk):**
   - Web/browser agents capture full HTML pages packed with invisible tracking scripts, CSS styling, vector icons (`<svg>`), and layout classes (`class="..."`).
   - API/database agents pull JSON records cluttered with empty fields (`"notes": null`, `"coupon": ""`, `"tags": []`).
2. **Compounding ("Quadratic") Costs:**
   - A 10 KB messy tool result received on Step 2 isn't paid for once—it gets resent and re-billed on Steps 3, 4, 5, ..., 20.
3. **Broken Prompt Caches & Slower Agents:**
   - LLM providers offer **50%–90% discounts** on repeated prompt prefixes ("prompt caching" / "KV-cache hits"). Naive compression tools rewrite past messages on every turn, which **invalidates the cache** and can actually *increase* your bill while corrupting code or breaking API calls.

---

### 2. How Stenix Solves It (In Plain English)

Stenix acts like a smart, ultra-fast **mailroom editor** sitting inside your own infrastructure between your AI agents and LLM providers:

1. **Removes Clutter Instantly (Deterministic Pruning):**
   - For **webpages (HTML)**, Stenix strips scripts, CSS, SVGs, and decorative layout tags while keeping the interactive controls the AI actually needs to click or read (`<input/>`, `<button>`, `id`, `href`, `placeholder`, `aria-label`, text).
   - For **API data (JSON)**, Stenix drops empty `null`, `""`, `{}`, and `[]` fields and unnecessary formatting whitespace.
   - For **code & logs**, Stenix removes excess blank lines and trailing spaces while preserving indentation so code remains valid.
2. **Protects Provider Discounts (`prefix_lock`):**
   - Stenix cleans each tool output **once, the moment it arrives**. Because older turns never change afterward, OpenAI, Anthropic, and Gemini recognize the unchanged history and apply their **cached-token discounts**.
3. **Compresses Old History Locally (Optional Semantic Folding):**
   - For very long workflows, Stenix can run a small, private local AI model (`Qwen2.5-1.5B`) on your own server to condense old, completed steps into 3–4 dense bullet points—while keeping the system prompt, recent turns, and active tool pairs completely intact.
4. **Proves Real Dollar ROI:**
   - Stenix reads the actual billing usage metadata returned by OpenAI, Anthropic, Gemini, and OpenRouter and translates byte reductions and cache hits into **model-accurate dollar savings** on a live dashboard.

---

### 3. Target Customers & Best-Fit Use Cases

Stenix delivers the highest ROI for teams running **multi-turn tool-calling agents** (typically spending **$3,000–$50,000+/month** on LLM APIs using frameworks like LangGraph, CrewAI, AutoGen, Playwright/Browser-Use, or custom agent loops):

| Customer Segment | Why They Overspend Today | How Stenix Helps |
| :--- | :--- | :--- |
| **Browser & QA Automation Agents** *(Web scraping, RPA, checkout/booking bots)* | Every browser action dumps 20–100 KB of raw DOM HTML full of `<script>`, `<style>`, `<svg>`, and CSS classes across 10–30 turns. | Removes non-functional HTML noise while keeping clickable buttons, inputs, links, and labels intact. |
| **Vertical B2B SaaS Copilots** *(CRM, ERP, support, e-commerce ops)* | Internal REST/GraphQL tools return verbose JSON payloads full of `null` and empty fields. | Strips empty JSON keys on arrival and preserves provider prompt caches across turns. |
| **AI Coding, DevOps & Incident Agents** *(PR reviewers, CI triage, log analyzers)* | Reading files, terminal logs, and stack traces expands context to 50K–150K+ tokens per run. | Preserves code indentation/newlines, locks prefixes for caching, and can fold old resolved turns locally. |
| **AI Development Agencies & Studios** | Build and host multi-provider agents for clients on fixed retainers—API bills directly eat agency margins. | One Stenix gateway routes OpenAI, Anthropic, Gemini, and OpenRouter simultaneously with per-call cost tracking. |

> **When Stenix is *not* a fit:** Simple single-turn Q&A chatbots (`1 short user question -> 1 reply`) with no tool outputs or multi-turn history have little bloat to compress.

---

### 4. Risk-Free Evaluation: The "48-Hour Shadow Audit"

Asking an engineering leader to let a new proxy modify production AI prompts on day one is a hard sell. Stenix solves this with built-in **Shadow Mode (`STENIX_MODE=shadow`)**:

1. **Zero Risk:** Stenix forwards the customer's **exact, unmodified prompt** to OpenAI/Anthropic/Gemini. Production AI behavior and accuracy cannot change.
2. **Real-World Proof:** In the background, Stenix runs its optimization engine and compares the original payload against what it *would* have sent, combining that with the provider's actual returned token usage.
3. **Clear Go/No-Go Decision:** After 48 hours, the live Control Plane dashboard shows exact verified payload reduction (`%`), KV-cache hit rate (`%`), proxy latency (`ms`), and projected monthly dollar savings. Switching to **Active Mode (`STENIX_MODE=active`)** is a single config flag.

---

### 5. Deployment Models & Commercial Packaging

| Model | How It Works | Ideal Buyer | Current Repo Support |
| :--- | :--- | :--- | :--- |
| **Self-Hosted VPC ("BYOC")** | Customer runs Stenix inside their own AWS/GCP/Azure VPC via Docker Compose. Prompts and proprietary data **never leave their network**. | Enterprise, Fintech, Healthtech, Legaltech, strict compliance teams. | **Production-ready core** (single-tenant Docker stack + SQLite WAL). |
| **Managed Cloud SaaS** | Customer signs up on a web portal, gets a Stenix gateway key, and changes one environment variable (`BASE_URL`). | Startups, indie SaaS builders, AI agencies wanting zero DevOps. | **UI funnel & onboarding modal implemented**; multi-tenant auth/DB isolation on roadmap (see Part III). |

#### Pricing Structures Modeled in the Product
The built-in ROI calculator (`ui/components/bento-sections.tsx`) and SaaS playbook (`STENIX_SAAS_PLAYBOOK.md`) outline two complementary commercial models:
- **Outcome-Aligned ("Self-Funding ROI"):** Base platform fee + share of verified savings — e.g., **`$299/mo + 10% of verified API savings` (capped at `$2,500/mo`)**. Because net savings exceed the fee, the product is strictly cash-flow positive for the buyer.
- **Tiered Usage / License:** Free 48-hour/14-day Shadow Audit → Starter (`$99–$199/mo`) → Growth (`$499/mo`) → Enterprise VPC License (`$1,500+/mo`).

---

### 6. Security, Privacy & Reliability (Non-Technical Summary)

- **Zero Prompt Retention:** Stenix's database (`stenix.db`) records **only operational telemetry** (`timestamp`, `provider`, `model`, `endpoint path`, `mode`, `byte counts`, `token counts`, `USD cost/savings`, `latency`, `folded flag`). It never saves prompt text, tool outputs, or AI answers to disk.
- **Fail-Open Reliability:** If Stenix encounters unexpected input or a local timeout, it automatically passes the original request straight through to the LLM provider rather than failing the user's request.
- **Pass-Through Credentials:** Customers can inject API keys via environment variables or pass their own provider keys per request.

---

## Part II: Technical Architecture & Engineering Reference

### 1. End-to-End Architecture & Data Flow

```mermaid
flowchart TD
    A["AI Agent / SDK<br/>POST /v1/chat/completions | /openai/... | /anthropic/... | /gemini/... | /openrouter/..."] --> B["StenixProxy (:8080)<br/>gateway/proxy.go"]
    B --> C{"GET /healthz or /readyz?"}
    C -- Yes --> C1["Return Local JSON Health/Readiness"]
    C -- No --> D{"POST + application/json<br/>& <= MAX_BODY_BYTES (32MB)?"}
    D -- No --> P["Forward Unchanged Upstream"]
    D -- Yes --> E{"Has tools, messages,<br/>contents, or object input[]?"}
    E -- No --> P
    E -- Yes --> F["Stage 1: canonicalizeTools<br/>Sort keys, trim metadata, preserve properties:{} / required:[] / cache_control"]
    F --> G["Stage 2: Multi-LLM Tool Output Pruner<br/>(prefix_lock = prune on arrival; windowed = keep recent)"]
    G --> G1["JSON: strip null, '', {}, [], sort keys"]
    G --> G2["HTML: drop script/style/svg/head/iframe & void tags,<br/>keep self-closing tags & 18 allowed attrs"]
    G --> G3["Plain Text: normalize CRLF, trim trailing spaces,<br/>preserve indentation & collapse 3+ blank lines"]
    G1 & G2 & G3 --> H["Stage 3: Chunked FoldHistory (if STENIX_FOLD=true)<br/>Align tool-pair-safe boundary, check SHA-256 cache"]
    H -- Cache Hit --> J["Reuse Cached Summary (<0.1 ms)<br/>Prefix stays byte-identical"]
    H -- Cache Miss --> I["POST 127.0.0.1:9931 llama-server<br/>Qwen2.5-1.5B, seed=42, temp=0, max_tokens=120"]
    I -- Success --> J
    I -- Timeout / Error --> K["Fallback to Stage 1+2 Pruned Payload"]
    J & K --> L{"Outer timeout (foldTimeout + 300ms)<br/>or JSON error?"}
    L -- Yes --> M["Fail-Open: Forward rawBody"]
    L -- No --> N{"STENIX_MODE?"}
    N -- SHADOW --> M
    N -- ACTIVE --> O["Forward Optimized Body Upstream"]
    M & O --> Q["Async Record MetricEvent to SQLite WAL (:9090)"]
    O & M --> R["Stream SSE Unbuffered (FlushInterval: -1)<br/>+ usageTapReadCloser extracts real provider usage"]
    R --> Q2["Async Update SQLite with prompt/cached tokens & USD breakdown"]
```

---

### 2. Repository & Component Map

| Layer | File | Responsibility |
| :--- | :--- | :--- |
| **Gateway Entrypoint** | `gateway/main.go` | Loads env configuration, initializes `ControlPlane`, `StateFolder`, `OptimizationEngine`, and `StenixProxy`; serves `:8080` (proxy) and `:9090` (control plane) with graceful `SIGINT`/`SIGTERM` shutdown (15s timeout). |
| **Reverse Proxy & Usage Tap** | `gateway/proxy.go` | Multi-provider routing, `/v1` path deduplication, per-provider auth injection, `MAX_BODY_BYTES` guard, fail-open circuit breaker, unbuffered SSE streaming, and `usageTapReadCloser` response parser. |
| **Optimization Engine** | `gateway/engine.go` | Non-chat bypass, Stage 1 (`canonicalizeTools`), Stage 2 (OpenAI Chat, OpenAI Responses, Anthropic Messages, Gemini native pruners for JSON/HTML/plain text). |
| **Semantic State Folder** | `gateway/fold.go` | Stage 3 chunked summarization via local `llama-server` (`http` or `unix://` socket), tool-pair-safe boundary alignment, Anthropic alternation guard, and 512-entry SHA-256 LRU-style FIFO cache. |
| **Model Pricing & Usage Parser** | `gateway/pricing.go` | Prefix-matched model pricing table (input & cached-read USD/1M tokens), multi-provider usage JSON parser, and `ComputeCostBreakdown` calculator. |
| **Control Plane & DB** | `gateway/control.go` | Pure-Go SQLite (`modernc.org/sqlite`) in WAL mode, async 4096-item channel ingestion + `sync.WaitGroup` flush, auto-migrations, `/healthz`, CORS `/api/stats`, and XSS-safe `/dashboard` fallback HTML. |
| **Gateway Tests** | `gateway/stenix_test.go` | 8 automated Go test suites covering pruning, schema safety, `prefix_lock`, folding, routing, fail-open, pricing, usage parsing, and SSE cache tracking. |
| **Container Runtime** | `gateway/Dockerfile`, `docker-compose.yml`, `entrypoint.sh`, `.env` | Multi-stage Go 1.27 static binary + `ghcr.io/ggml-org/llama.cpp:server`, init-container HuggingFace model downloader, sidecar launcher, and resource limits (1.5G–3G RAM, 1–4 CPU). |
| **Web Landing & Sandbox** | `ui/app/page.tsx`, `ui/components/hero-sandbox.tsx`, `ui/components/bento-sections.tsx` | Next.js 15 + React 19 + Tailwind CSS + shadcn/ui landing page, interactive preset payload inspector (`dom`, `json`, `fold`), 4-stage architecture cards, and ROI calculator. |
| **Shadow Audit Onboarding** | `ui/components/shadow-audit-modal.tsx`, `ui/app/api/audit-request/route.ts` | 3-step Shadow Mode Docker quickstart modal (provider-specific `.env` & SDK snippets) + API route with optional `AUDIT_WEBHOOK_URL` forwarding. |
| **Live Control Dashboard** | `ui/app/dashboard/page.tsx` | Real-time dashboard polling `:9090/api/stats` every 2s for tokens saved, model-aware USD savings vs. provider-billed USD, KV-cache hit rate, payload cut %, and per-request trace table. |

---

### 3. Deep Dive Into Gateway Subsystems (`gateway/`)

#### A. Multi-Provider Routing, Auth & Streaming (`gateway/proxy.go`)
- **Simultaneous Provider Routes:**
  - `/openai/...` → `OPENAI_UPSTREAM_URL` (default `https://api.openai.com`)
  - `/anthropic/...` → `ANTHROPIC_UPSTREAM_URL` (default `https://api.anthropic.com`)
  - `/gemini/...` → `GEMINI_UPSTREAM_URL` (default `https://generativelanguage.googleapis.com`)
  - `/openrouter/...` → `OPENROUTER_UPSTREAM_URL` (default `https://openrouter.ai/api`)
  - Any unprefixed path (e.g. `/v1/chat/completions`, `/v1/messages`, `/v1/responses`) → `UPSTREAM_URL` (default `https://openrouter.ai/api`), with `detectProviderName` inferring provider from host/path.
- **Path Joining (`joinTargetPath`):** Prevents duplicate `/v1/v1/...` when `UPSTREAM_URL` already ends with `/v1` or `/openai` (e.g., Gemini's OpenAI-compatible endpoint `/v1beta/openai`).
- **Authentication Injection (`applyAuthHeaders`):**
  - If `UPSTREAM_API_KEY` is set, it overrides auth for all upstream routes.
  - Otherwise, if the client sends no auth header (or `FORCE_UPSTREAM_KEY=true`), Stenix injects the matching provider key (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, or `OPENROUTER_API_KEY`) using the provider's native header:
    - Anthropic → `x-api-key` (clears `Authorization`)
    - Gemini native → `x-goog-api-key` (clears `Authorization`)
    - Gemini `/openai` compat, OpenAI, OpenRouter → `Authorization: Bearer ...`
- **Zero-Buffer SSE Streaming & Fail-Open Guards:**
  - Uses `httputil.ReverseProxy` with `FlushInterval: -1` and `sseFlusherWriter` so streamed tokens flush immediately.
  - Clears `Accept-Encoding` on upstream requests so uncompressed responses can be inspected by `usageTapReadCloser`.
  - Requests exceeding `MAX_BODY_BYTES` (default `32 MB`) bypass reading into memory via `io.MultiReader` and stream upstream unchanged.
  - Optimization runs under an outer timeout (`FOLD_TIMEOUT_MS + 300ms`); any timeout or JSON parse error fails open to `rawBody`.
  - Local operational endpoints on `:8080`: `GET /healthz` and `GET /readyz` (reports `mode`, `cache_mode`, `fold_enabled`).

#### B. Optimization Engine (`gateway/engine.go`)
- **Non-Chat Bypass:** Requests lacking `tools`, `messages`, `contents`, or an object-array `input` (e.g., `/v1/embeddings`, `/v1/moderations`) return `raw` untouched with `Bypassed: true` so non-chat calls neither break nor skew metrics.
- **Stage 1 — Schema-Safe `canonicalizeTools`:**
  - Recursively normalizes tool definitions: sorts JSON object keys deterministically during `json.Marshal`, trims non-value string whitespace, and drops `null` metadata keys while **preserving** `default`, `const`, `enum`, `examples` values (including explicit `null`s inside them), empty schema maps/arrays (`"properties": {}`, `"required": []`), and Anthropic `"cache_control"` markers.
- **Stage 2 — Multi-LLM Deterministic Tool Output Pruning:**
  - **Cache Mode (`STENIX_CACHE_MODE`):**
    - `prefix_lock` *(default)*: Prunes tool outputs immediately on arrival (`cutoff = total`) so once a message enters history, its serialized bytes **never mutate on later turns**—keeping OpenAI, Anthropic, and Gemini KV-caches intact.
    - `windowed`: Only prunes messages older than `STENIX_KEEP_RECENT` (default `3`).
  - **Supported Payload Schemas:**
    - **OpenAI Chat Completions:** `messages[]` with `role: "tool"` (string or `text` content blocks).
    - **OpenAI Responses API:** `input[]` items with `type: "function_call_output"`.
    - **Anthropic Messages API:** `messages[]` with `role: "user"` containing `content[]` blocks of `type: "tool_result"`.
    - **Google Gemini Native API:** `contents[].parts[].functionResponse.response` (object map or string).
  - **Content-Type Pruners (`pruneContentString`):**
    1. **JSON (`pruneAny`):** Parses `{...}` or `[...]` strings, recursively removes `null`, empty strings `""`, empty arrays `[]`, and empty objects `{}`, trims strings, and re-marshals compactly with sorted keys.
    2. **HTML (`pruneHTML`):** Triggered by HTML markers (`<!doctype html`, `<html`, `<body`, `<div`, `<table`, `<main`, `<section`, `<article`, `<form`, `<ul`, `<ol`, `<nav`, `<header`, `<footer`). Uses `golang.org/x/net/html` tokenizer:
       - Drops subtrees of `containerSkipTags`: `script`, `style`, `svg`, `noscript`, `head`, `iframe`, `template`.
       - Omits `voidSkipTags` without corrupting `skipDepth`: `meta`, `link`, `base`, `area`, `embed`, `param`, `source`, `track`, `col`, `wbr`.
       - Preserves `SelfClosingTagToken` elements (`<input .../>`, `<img .../>`).
       - Filters attributes to 18 semantic/interactive attributes (`id`, `name`, `href`, `role`, `type`, `value`, `placeholder`, `aria-label`, `title`, `alt`, `disabled`, `checked`, `for`, `action`, `method`, `selected`, `readonly`, `required`) with HTML escaping and boolean attribute support.
       - Collapses excessive whitespace inside text nodes.
    3. **Plain Text & Code (`prunePlainText`):** Normalizes `\r\n` → `\n`, trims trailing spaces/tabs per line, and collapses 3+ consecutive newlines to 2 while **preserving leading indentation** (safe for Python, YAML, diffs, stack traces).

#### C. Chunked Semantic State Folding (`gateway/fold.go`)
When `STENIX_FOLD=true`, `FoldHistory` compacts stale conversation turns in `messages[]`:
- **Guardrails:**
  - Keeps all leading `system` and `developer` messages (`startIdx`).
  - Keeps at least `STENIX_KEEP_RECENT` (`3`) recent messages verbatim (`maxEnd`).
  - Requires at least `FOLD_CHUNK_SIZE` (`6`) foldable messages totaling at least `FOLD_MIN_BYTES` (`3000` bytes) per chunk.
- **Tool-Pair & Role-Alternation Safety:**
  - `alignSafeBoundaryBackward` and `isSafeSuffixStart` ensure cuts never land on `role: "tool"`, `system`, `developer`, or a `user` message containing `tool_result` blocks—preventing orphaned tool outputs (HTTP 400 errors).
  - Prefers cutting right before an `assistant` message so no synthetic message is needed; if a chunk must cut before a plain `user` message, inserts `"role": "assistant", "content": "Acknowledged compacted state."` after the `[STENIX COMPACTED STATE SUMMARY]` user message to satisfy Anthropic's strict `user → assistant` alternation rule.
- **Deterministic Sidecar & Cache:**
  - Hashes each chunk (`SHA-256`) and caches summaries in memory (bounded FIFO eviction at `512` entries). Cache hits return in `<0.1 ms` and keep the compacted prefix byte-identical across subsequent turns until the next chunk fills.
  - On cache miss, sends up to `18000` bytes (`maxFoldInputBytes`) to `FOLD_ENDPOINT` (`http://127.0.0.1:9931/v1/chat/completions` or `unix://` socket) using `temperature: 0.0`, `seed: 42`, `max_tokens: 120`, under `FOLD_TIMEOUT_MS` (`1500 ms`). On timeout/error, falls back cleanly to keeping remaining turns verbatim (Stage 1+2 pruned).

#### D. Provider Usage Parsing, Pricing & Control Plane (`gateway/pricing.go`, `gateway/control.go`)
- **Live Response Usage Tap (`usageTapReadCloser`):**
  - Wraps HTTP `200 OK` `application/json` (up to `512 KB`) and `text/event-stream` SSE responses (lines up to `256 KB`) without blocking streaming.
  - Extracts `model`, `prompt_tokens`/`input_tokens`/`promptTokenCount`, `cached_tokens`/`cache_read_input_tokens`/`cachedContentTokenCount`, `completion_tokens`/`output_tokens`/`candidatesTokenCount`, and OpenRouter's `usage.cost` across OpenAI Chat, OpenAI Responses, Anthropic Messages, Gemini Native, and OpenRouter.
- **Model-Aware Cost Breakdown (`ComputeCostBreakdown`):**
  - Prefix-matches model names (stripping OpenRouter vendor prefixes like `anthropic/` and normalizing `.` vs `-`) against built-in USD/1M token rates for OpenAI (`gpt-4.1*`, `gpt-4o*`, `o1*`, `o3*`, `o4-mini`), Anthropic (`claude-opus-4`, `claude-sonnet-4`, `claude-3-7-sonnet`, `claude-3-5-*`, `claude-haiku-4`, `claude-3-*`), Gemini (`gemini-2.5-*`, `gemini-2.0-flash`, `gemini-1.5-*`), DeepSeek (`deepseek-r1`/`reasoner`/`v3`/`chat`), and Qwen (`qwen-2.5`), with fallback `$3.00 / $0.75` per 1M.
  - Scales `effectiveTokensSaved` from real provider `prompt_tokens` using `(origBytes - prunedBytes) / origBytes` (in `SHADOW` mode) or `(origBytes - prunedBytes) / prunedBytes` (in `ACTIVE` mode), falling back to `(origBytes - prunedBytes) / 4` when provider usage isn't returned.
  - Separately tracks `provider_billed_usd`, `pruning_saved_usd`, and `cache_saved_usd`.
- **SQLite WAL Control Plane (`:9090`):**
  - Uses `modernc.org/sqlite` (pure Go, `CGO_ENABLED=0`) with `WAL` mode, `synchronous=NORMAL`, `busy_timeout=5000`, auto-migrations, and index on `req_id`.
  - Buffers inserts and response usage updates in a `4096`-capacity channel processed by `ingestLoop` and drained cleanly via `Close()` (`sync.WaitGroup`).
  - Serves `GET /healthz`, CORS-enabled `GET /api/stats` (aggregates + last 15 requests), and an XSS-safe DOM-API fallback UI at `GET /dashboard`.

---

### 4. Configuration & Deployment Reference

#### Environment Variables (`gateway/.env` / `Dockerfile` / `proxy.go`)

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `PORT` / `CONTROL_PORT` | `8080` / `9090` | Proxy data-plane port and Control Plane API/dashboard port. |
| `UPSTREAM_URL` | `https://openrouter.ai/api` | Default upstream for unprefixed paths (`/v1/...`). |
| `OPENAI_UPSTREAM_URL` / `ANTHROPIC_UPSTREAM_URL` / `GEMINI_UPSTREAM_URL` / `OPENROUTER_UPSTREAM_URL` | Official provider URLs | Override base URLs for `/openai`, `/anthropic`, `/gemini`, `/openrouter` routes. |
| `UPSTREAM_API_KEY` | *(empty)* | Global upstream API key overriding all routes. |
| `OPENAI_API_KEY` / `ANTHROPIC_API_KEY` / `GEMINI_API_KEY` / `OPENROUTER_API_KEY` | *(empty)* | Per-provider fallback keys injected when client omits auth (or if `FORCE_UPSTREAM_KEY=true`). |
| `FORCE_UPSTREAM_KEY` | `false` | Overwrite dummy client keys with configured provider key. |
| `MAX_BODY_BYTES` | `33554432` (32 MB) | Maximum request body buffered for optimization; larger payloads pass through untouched. |
| `STENIX_MODE` | `active` | `active` (send optimized payload) or `shadow` (forward `rawBody`, log counterfactual savings). |
| `STENIX_CACHE_MODE` | `prefix_lock` | `prefix_lock` (KV-cache-safe prune on arrival) or `windowed` (skip recent messages). |
| `STENIX_KEEP_RECENT` | `3` | Recent messages preserved verbatim by `windowed` mode and `FoldHistory`. |
| `STENIX_FOLD` | `true` | Enable/disable Stage 3 local `llama-server` semantic folding. |
| `FOLD_ENDPOINT` | `http://127.0.0.1:9931/v1/chat/completions` | Local sidecar HTTP or `unix://` socket endpoint. |
| `FOLD_MIN_BYTES` / `FOLD_CHUNK_SIZE` / `FOLD_TIMEOUT_MS` | `3000` / `6` / `1500` | Chunk thresholds and sidecar sub-timeout in ms. |
| `FOLD_MODEL` | `local-folder` | Model name passed to sidecar `/v1/chat/completions`. |
| `MODEL_PATH` / `MODEL_FILENAME` / `MODEL_URL` / `SKIP_MODEL_DOWNLOAD` | `qwen2.5-1.5b-instruct-q5_k_m.gguf` | Local GGUF model download and sidecar configuration. |
| `LLAMA_THREADS` / `LLAMA_CTX_SIZE` | `4` / `8192` | `llama-server` thread count and context window. |
| `STENIX_DB` | `./stenix.db` (`/data/stenix.db` in Docker) | SQLite database file path. |
| `PROXY_BIND_IP` | `0.0.0.0` | Host bind IP for port `8080` in `docker-compose.yml` (`9090` binds to `127.0.0.1`). |

#### UI Environment Variables (`ui/`)
- `NEXT_PUBLIC_STENIX_CONTROL_URL` (default `http://localhost:9090`) — Control Plane API URL polled by `/dashboard`.
- `AUDIT_WEBHOOK_URL` — Optional webhook endpoint notified by `POST /api/audit-request` when a user submits the 48-Hour Shadow Audit modal.
- `NEXT_PUBLIC_CALCOM_URL` — Optional booking link displayed inside `ShadowAuditModal`.

#### Automated Test Coverage (`gateway/stenix_test.go`)
The Go suite verifies all critical invariants across 8 test functions:
1. `TestToolSchemaPreservesEmptyPropertiesAndSortsKeys`
2. `TestPruneHTMLPreservesSelfClosingAndHandlesVoidMeta`
3. `TestPrunePlainTextPreservesCodeIndentation`
4. `TestMultiLLMFormatsAndPrefixLockImmutability`
5. `TestFoldHistoryPreservesToolPairingAndCachesPrefix`
6. `TestProxyMultiProviderRoutingShadowFailOpenAndControlPlane`
7. `TestModelPricingAndUsageParsingAcrossProviders`
8. `TestProxySSEUsageAndCacheHitTracking`

---

## Part III: Current Maturity, Caveats & Multi-Tenant Roadmap

### What Is Production-Ready Today (Single-Tenant / VPC)
- Full multi-provider reverse proxy (`/openai`, `/anthropic`, `/gemini`, `/openrouter`, and default `UPSTREAM_URL`) with unbuffered SSE streaming and fail-open circuit breaking.
- KV-cache-safe deterministic pruning (`prefix_lock`) across OpenAI Chat, OpenAI Responses, Anthropic Messages, and Gemini native payloads.
- Tool-pair-safe, SHA-256-cached chunked semantic folding (`STENIX_FOLD`).
- Model-aware cost & provider cache-hit telemetry parsed directly from upstream JSON and SSE responses, persisted in SQLite WAL, and visualized in both `:3000/dashboard` and `:9090/dashboard`.

### Operational Caveats & Gaps Before Multi-Tenant Cloud SaaS
1. **CPU Folding Latency:** Running `Qwen2.5-1.5B-Instruct` on CPU (`STENIX_FOLD=true`) for a fresh 3–18 KB chunk can hit the `1500 ms` timeout (falling back gracefully to deterministic pruning). For strict `<5 ms` TTFT without a GPU, set `STENIX_FOLD=false` or tune `FOLD_TIMEOUT_MS`.
2. **Landing Page Sandbox (`ui/components/hero-sandbox.tsx`):** Displays static illustrative presets matching the Go engine's transformations; live traffic inspection occurs on `/dashboard`.
3. **Single-Tenant Security & Storage (`gateway/control.go`, `gateway/proxy.go`):**
   - Currently `/api/stats` is unauthenticated (`Access-Control-Allow-Origin: *`) and `:8080` does not issue or validate per-tenant `stenix_live_...` keys.
   - Before hosting a multi-tenant Cloud SaaS, add tenant authentication/keys in `proxy.go` & `ui/`, add `tenant_id` isolation (and Postgres/ClickHouse for multi-replica cloud deployments), and connect per-tenant usage rollups to Stripe Billing Meters.
