# Stenix Codebase Deep Dive & Production Evaluation

> **Workspace:** `stenix` (`gateway/` + `ui/`)  
> **TL;DR:** Stenix is a self-hosted Go reverse proxy (`:8080`) paired with an optional local `llama-server` CPU sidecar (`:9931`), an embedded SQLite WAL telemetry control plane (`:9090`), and a Next.js 15 landing page + live dashboard (`:3000`). It sits between your AI agents and LLM providers (OpenAI, Anthropic, Google Gemini, OpenRouter, or custom OpenAI-compatible endpoints) to shrink multi-turn prompt payloads without breaking provider KV-caches or tool-call pairing.

---

## 1. What Problem Does Stenix Solve?

Modern autonomous AI agents (coding agents, browser/DOM agents, tool-calling workflows) are **stateless at the HTTP layer**. On every turn of an agent loop, the client resends the **entire conversation history**—system prompt, tool schemas, every previous tool output, and every assistant response.

Over 10–20 turns, this creates three real problems:
1. **Payload Bloat:** Browser tools dump huge raw HTML pages full of `<script>`, `<style>`, `<svg>`, tracking `data-*` attributes, and CSS classes. API tools dump verbose JSON full of `null`, `""`, `{}`, and `[]` fields.
2. **Quadratic Token Costs:** Because history is resent on every turn, a 5 KB tool output at turn 2 gets paid for again at turns 3, 4, 5, ..., 20.
3. **Context Window Overflow & Latency:** Larger prompts slow down upstream Time-To-First-Token (TTFT) and eventually hit model context limits.

Stenix solves this transparently at the **network proxy layer** so you don't have to rewrite every agent framework—you point `OPENAI_BASE_URL` (or provider-prefixed routes `/openai`, `/anthropic`, `/gemini`, `/openrouter`) at Stenix.

---

## 2. Repository Structure & Component Map

| Component | File | Purpose |
| :--- | :--- | :--- |
| **Gateway Entrypoint** | `gateway/main.go` | Reads env vars, initializes ControlPlane, StateFolder, OptimizationEngine, and StenixProxy, and runs HTTP servers on `:8080` and `:9090` with `ReadHeaderTimeout` and graceful shutdown. |
| **Multi-LLM Reverse Proxy** | `gateway/proxy.go` | Routes default `UPSTREAM_URL` plus `/openai`, `/anthropic`, `/gemini`, and `/openrouter` prefixes; deduplicates `/v1` path joins; injects per-provider auth keys; enforces `MAX_BODY_BYTES` & fail-open circuit breaker; streams SSE unbuffered (`FlushInterval: -1`); serves `/healthz` and `/readyz`. |
| **Optimization Engine** | `gateway/engine.go` | Stage 1 (lossless schema-safe `tools` canonicalization) and Stage 2 (KV-cache-safe deterministic JSON/HTML/code pruning across OpenAI Chat, OpenAI Responses, Anthropic Messages, and Gemini native formats; bypasses embeddings/non-chat JSON). |
| **Semantic Folder** | `gateway/fold.go` | Stage 3—when stale history reaches `FOLD_CHUNK_SIZE` (`6` msgs) and `FOLD_MIN_BYTES` (`3000` bytes), folds completed chunks at tool-pair-safe boundaries via local `llama-server` (`Qwen2.5-1.5B-Instruct`) with a bounded SHA-256 summary cache. |
| **Control Plane** | `gateway/control.go` | Embedded pure-Go SQLite (`modernc.org/sqlite`) with WAL mode, automatic `provider` migration, async buffered ingestion (`2048`), `sync.WaitGroup` shutdown flush, `/healthz`, CORS-enabled `/api/stats`, and XSS-safe fallback `/dashboard` on `:9090`. |
| **Test Suite** | `gateway/stenix_test.go` | Unit & integration tests covering tool schema preservation, HTML self-closing/void tags, code indentation preservation, multi-LLM formats, `prefix_lock` KV-cache immutability, chunked cached folding, routing, fail-open, and SQLite persistence. |
| **Container & Sidecar** | `gateway/Dockerfile`, `docker-compose.yml`, `entrypoint.sh`, `.env` | Downloads `qwen2.5-1.5b-instruct-q5_k_m.gguf` from HuggingFace, runs `llama-server` on `127.0.0.1:9931`, and starts the `stenix` binary. |
| **Landing & Live UI** | `ui/app/page.tsx`, `ui/components/hero-sandbox.tsx`, `ui/components/bento-sections.tsx`, `ui/app/dashboard/page.tsx` | Next.js 15 landing page, interactive preset inspector, ROI calculator, and live Control Plane dashboard polling `:9090/api/stats` (including provider column). |

---

## 3. How It Works Internally (Step-by-Step)

```mermaid
flowchart TD
    A["AI Agent / SDK<br/>POST /v1/chat/completions | /openai/... | /anthropic/... | /gemini/..."] --> B["StenixProxy (:8080)<br/>gateway/proxy.go"]
    B --> C{"GET /healthz or /readyz?"}
    C -- Yes --> C1["Return Local JSON Status"]
    C -- No --> D{"POST + application/json<br/>& <= MAX_BODY_BYTES?"}
    D -- No --> P["Forward Unchanged Upstream"]
    D -- Yes --> E{"Contains messages, tools,<br/>input[] or contents?"}
    E -- No --> P
    E -- Yes --> F["Stage 1: canonicalizeTools<br/>Sort keys, keep properties:{} & required:[]"]
    F --> G["Stage 2: Multi-LLM Tool Output Pruner<br/>(prefix_lock = prune immediately on arrival)"]
    G --> G1["JSON: strip null, '', {}, [], sort keys"]
    G --> G2["HTML: drop script/style/svg/void meta,<br/>keep input/img self-closing & safe attrs"]
    G --> G3["Plain Text: preserve newlines & indentation,<br/>trim trailing spaces & extra blank lines"]
    G1 & G2 & G3 --> H["Stage 3: Chunked FoldHistory (if enabled)<br/>Align safe tool-pair boundary, check SHA-256 cache"]
    H -- Cache Hit --> J["Reuse Exact Cached Summary<br/>(Prefix stays byte-identical)"]
    H -- Cache Miss --> I["POST 127.0.0.1:9931 llama-server<br/>seed=42, timeout=1500ms, max_tokens=120"]
    I -- Success --> J
    I -- Timeout / Error --> K["Keep Stage 1+2 pruned payload"]
    J & K --> L{"Outer timeout (1.8s)<br/>or JSON error?"}
    L -- Yes --> M["Fail-Open: Send original rawBody"]
    L -- No --> N{"STENIX_MODE?"}
    N -- SHADOW --> M
    N -- ACTIVE --> O["Send optimized body upstream"]
    M & O --> Q["Async log MetricEvent (with provider) to SQLite WAL (:9090)"]
    O & M --> R["Stream upstream SSE back<br/>FlushInterval: -1"]
```

### Step 1: Multi-Provider Routing & Streaming (`gateway/proxy.go`)
- **Simultaneous multi-LLM routing:**
  - `/openai/...` → `OPENAI_UPSTREAM_URL` (default `https://api.openai.com`)
  - `/anthropic/...` → `ANTHROPIC_UPSTREAM_URL` (default `https://api.anthropic.com`)
  - `/gemini/...` → `GEMINI_UPSTREAM_URL` (default `https://generativelanguage.googleapis.com`)
  - `/openrouter/...` → `OPENROUTER_UPSTREAM_URL` (default `https://openrouter.ai/api`)
  - Any unprefixed path (`/v1/chat/completions`, `/v1/messages`, `/v1/responses`) → `UPSTREAM_URL` (default `https://openrouter.ai/api`).
- **Clean `/v1` path joining:** `joinTargetPath` strips duplicate `/v1` prefixes when `UPSTREAM_URL` already ends with `/v1` or `/openai` (such as Gemini's OpenAI-compatible endpoint).
- **Auth injection:** Supports global `UPSTREAM_API_KEY` or per-provider fallback keys (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, `OPENROUTER_API_KEY`), automatically setting `x-api-key` (Anthropic), `x-goog-api-key` (Gemini native), or `Authorization: Bearer ...` (OpenAI/OpenRouter/Gemini OpenAI-compat). Set `FORCE_UPSTREAM_KEY=true` to overwrite dummy client tokens.
- **Zero-buffer streaming & fail-open safety:** `FlushInterval: -1` + `sseFlusherWriter` streams SSE chunks immediately. Non-JSON payloads and bodies larger than `MAX_BODY_BYTES` (32 MB default) pass through untouched. Invalid JSON or optimization timeouts (`foldTimeout + 300ms`) fail open to `rawBody`.
- **Health endpoints:** `GET /healthz` and `GET /readyz` on `:8080` (plus `/healthz` on `:9090`) respond locally without calling upstream.

### Step 2: KV-Cache-Safe Deterministic Engine (`gateway/engine.go`)
- **Bypass non-chat endpoints:** Payloads without `tools`, `messages`, `contents`, or object-array `input` (e.g., `/v1/embeddings`) return `raw` byte-for-byte with `Bypassed: true` and do not skew compression stats.
- **Stage 1 — Schema-Safe `canonicalizeTools`:** Sorts all JSON object keys alphabetically via `json.Marshal` and trims string whitespace while **preserving** `"properties": {}`, `"required": []`, `"enum"`, `"default"`, `"const"`, `"additionalProperties"`, and Anthropic `"cache_control"` markers.
- **Stage 2 — `STENIX_CACHE_MODE=prefix_lock` (default) vs `windowed`:**
  - In `prefix_lock` mode, tool outputs are pruned **immediately on arrival** so once a message enters history, its serialized bytes **never mutate on later turns**—keeping OpenAI, Anthropic, and Gemini KV/prompt caches warm.
  - Supports **OpenAI Chat** (`role: "tool"`), **OpenAI Responses** (`input` items with `type: "function_call_output"`), **Anthropic Messages** (`role: "user"` with `tool_result` string or `[{"type": "text", "text": ...}]`), and **Gemini Native** (`contents` `parts[].functionResponse.response`).
  - **HTML Pruner (`pruneHTML`):** Drops `<script>`, `<style>`, `<svg>`, `<noscript>`, `<head>`, `<iframe>`, `<template>` subtrees and void `<meta>`/`<link>` tags (without corrupting `skipDepth`), preserves `SelfClosingTagToken` elements like `<input .../>` and `<img .../>`, escapes attribute values, and keeps 19 interactive/semantic attributes (`id`, `name`, `href`, `role`, `type`, `value`, `placeholder`, `aria-label`, `title`, `alt`, `disabled`, `checked`, `for`, `action`, `method`, `selected`, `readonly`, `required`).
  - **Plain-Text Pruner (`prunePlainText`):** Preserves newlines and code indentation (Python, YAML, diffs, stack traces) while normalizing `\r\n` → `\n`, trimming trailing line spaces, and collapsing 3+ consecutive newlines.

### Step 3: Chunked, Tool-Pair-Safe Semantic Folding (`gateway/fold.go`)
When `STENIX_FOLD=true`, `FoldHistory` compacts stale history without breaking API rules or thrashing prompt caches:
1. **Preserves prefixes & recent turns:** Never folds leading `system` or `developer` messages (`startIdx`) and keeps at least `STENIX_KEEP_RECENT` (`3`) recent messages verbatim.
2. **Never orphans `tool` / `tool_result` pairs:** `alignSafeBoundaryBackward` and `isSafeSuffixStart` ensure cuts never land on `role: "tool"` or a `user` message containing `tool_result` blocks, and prefer landing on `assistant` boundaries (inserting an `assistant` acknowledgment only when consecutive `user` messages would otherwise occur for Anthropic strict alternation).
3. **Chunked & cached:** Processes completed chunks (`FOLD_CHUNK_SIZE=6` messages and `>= FOLD_MIN_BYTES=3000` bytes) and caches each chunk's summary by SHA-256 hash (`max 512` entries, `seed: 42`), so subsequent turns hit the cache in `<0.1 ms` and send an identical prefix until the next chunk fills. Caps each sidecar transcript at `18000` bytes so `llama-server` (`8192` ctx) doesn't overflow.

### Step 4: Control Plane & Telemetry (`gateway/control.go` & `ui/`)
- SQLite runs with `PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; PRAGMA busy_timeout=5000;` and automatically migrates the `provider` column on existing `stenix.db` files.
- `Close()` closes the channel and waits on a `sync.WaitGroup` so all buffered metrics flush cleanly before exit.
- `:9090/api/stats` feeds the Next.js live dashboard at `:3000/dashboard` (including per-request `PROVIDER`), and `:9090/dashboard` renders an XSS-safe DOM-API fallback UI.

---

## 4. Worked Examples (Before & After)

### Example 1: Bloated Tool JSON
**Input:**
```json
{
  "order_id": "9912",
  "status": "paid",
  "notes": null,
  "coupon": "",
  "metadata": {},
  "tags": [],
  "items": [{ "sku": "SKU-44", "qty": 1, "gift_msg": null, "custom_fields": {} }]
}
```
**Output (`pruneAny` + `json.Marshal`):**
```json
{"items":[{"qty":1,"sku":"SKU-44"}],"order_id":"9912","status":"paid"}
```

### Example 2: Interactive Checkout DOM (with `<input/>` & void `<meta>`)
**Input:**
```html
<html>
  <head><script>track()</script><style>.x{}</style></head>
  <body>
    <meta itemprop="price" content="42">
    <div class="wrap" data-id="1">
      <input type="email" placeholder="Work email" required />
      <button id="pay-now" class="btn">Complete Purchase</button>
      <svg viewBox="0 0 24 24"><path d="M0 0"/></svg>
    </div>
  </body>
</html>
```
**Output (`pruneHTML`):**
```html
<html><body><div><input type="email" placeholder="Work email" required/><button id="pay-now">Complete Purchase</button></div></body></html>
```

### Example 3: Python Code Tool Output
**Input:**
```python
def calc(x):   
    if x > 0:	
        return x * 2


    return 0
```
**Output (`prunePlainText`):** Preserves indentation and line structure cleanly instead of flattening to one line.

---

## 5. Impact on You as a User

| Dimension | Impact |
| :--- | :--- |
| **Multi-LLM Flexibility** | One gateway instance handles OpenAI (`/openai/v1`), Anthropic (`/anthropic`), Gemini (`/gemini`), OpenRouter (`/openrouter`), and default `UPSTREAM_URL` simultaneously. |
| **KV-Cache Economics** | With `prefix_lock` + chunked cached folding, deterministic pruning no longer mutates past turns on every request, letting OpenAI/Anthropic/Gemini prompt caches hit alongside payload compression. |
| **Zero-Code Safety** | `STENIX_MODE=shadow` lets you audit real savings before mutating traffic; fail-open circuit breakers + `/healthz` + `/readyz` protect production uptime. |
| **Latency** | Deterministic pruning takes `< 1 ms`; SSE streaming adds zero buffering; cached fold chunks return in `< 0.1 ms` (only new chunks wait up to `FOLD_TIMEOUT_MS=1500` on CPU). |
| **Privacy & Footprint** | 100% self-hosted in your VPC; deterministic-only mode (`STENIX_FOLD=false`) needs minimal RAM/CPU, while `STENIX_FOLD=true` uses ~1.5–3 GB RAM for `Qwen2.5-1.5B`. |

---

## 6. Honest Verdict: Is It Worth It Now?

**Yes—especially with deterministic `prefix_lock` pruning (`STENIX_FOLD=false` or `STENIX_MODE=shadow` first), and now safe to test with `STENIX_FOLD=true` as well.**

- **Why it is worth it now:**
  1. All major protocol hazards (orphaned `tool`/`tool_result` pairs causing HTTP `400`s, dropped `<input/>` self-closing tags, void `<meta>` wiping out pages, flattened Python/diff newlines, stripped `"properties": {}` tool schemas, and per-turn KV-cache busting) have been fixed and covered by automated Go tests (`gateway/stenix_test.go`).
  2. One proxy now serves OpenAI, Anthropic, Gemini, and OpenRouter reliably with unbuffered SSE streaming and WAL-backed SQLite observability.
- **Remaining caveats to keep in mind:**
  1. **CPU folding latency:** If `STENIX_FOLD=true` runs on CPU without a GPU, summarizing a fresh 3–18 KB chunk with `Qwen2.5-1.5B` can still hit the `1500 ms` sub-timeout (failing open cleanly to deterministic pruning). Tune `FOLD_TIMEOUT_MS` or disable folding (`STENIX_FOLD=false`) if strict sub-5ms TTFT matters more than semantic summarization.
  2. **Landing-page sandbox (`ui/components/hero-sandbox.tsx`):** The landing page inspector demonstrates static presets aligned with the Go engine's outputs; live traffic inspection happens on `/dashboard` (`:3000/dashboard` or `:9090/dashboard`).
  3. **Token/dollar telemetry:** Dashboard token savings remain an estimate (`(orig_bytes - pruned_bytes) / 4` at `$3.00 / 1M` tokens) rather than exact provider billing reconciliation.
