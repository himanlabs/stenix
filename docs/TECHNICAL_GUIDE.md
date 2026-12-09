# Stenix Technical Architecture & Operations Guide

> **Stack:** Go 1.27 (`gateway/`, layered MVC/Clean Architecture, pure-Go SQLite WAL, optional `llama-server` sidecar) + Next.js 15 / React 19 / TypeScript (`ui/`).  
> **Scope:** Complete engineering reference covering package layout, request/optimization/safety/caching pipelines, HTTP contracts, configuration, Docker deployment, security fixes, and verification.

---

## 1. Layered MVC Project Structure

Both `gateway/` and `ui/` follow strict separation between **Models**, **Stores/API Clients**, **Domain Services**, **Controllers**, and **Views**:

### `gateway/` (Go 1.27 Module `stenix`)

| Layer | File / Package | Responsibility |
| :--- | :--- | :--- |
| **Composition Root** | [`cmd/stenix/main.go`](../gateway/cmd/stenix/main.go) | Loads config, initializes `SQLiteStore`, `optimizer.Engine`, `stepcache.Tracker`, `control.Controller`, and `proxy.StenixProxy`; manages HTTP servers (`:8080`, `:9090`), `ReadHeaderTimeout`, and graceful shutdown flush. |
| **Configuration** | [`internal/config/config.go`](../gateway/internal/config/config.go) | Centralized `Config` struct & `Load()` env parser (`STENIX_*`, `PORT`, `CONTROL_PORT`, `PROXY_BIND_IP`, `UPSTREAM_URL`). |
| **Domain Models** | [`internal/model/types.go`](../gateway/internal/model/types.go) | Shared value types: `SafetyStats`, `OptimizationStats`, `CacheBreakInfo`, `ProviderUsage`, `MetricEvent`, `UsageUpdate`, `OutcomeEvent`, `ArmSummary`, `CanaryReport`. |
| **Repository (Store)** | [`internal/store/sqlite.go`](../gateway/internal/store/sqlite.go) | Embedded SQLite (`modernc.org/sqlite`, WAL mode + `busy_timeout=5000`), schema migrations, async buffered ingestion (`2048` queue), `Record`, `RecordUsage`, `RecordOutcome`, `QueryAggregates`, `QueryRecent`, `ComputeCanaryReport`. |
| **Optimizer Service** | [`internal/optimizer/engine.go`](../gateway/internal/optimizer/engine.go) | Orchestrates Stage 1–3 (`Engine.Optimize`), non-chat bypass, `resultCache` (`1024` entries, `32 MB` byte cap) for deduplicated safety stats. |
| **HTML & Safety** | [`internal/optimizer/html.go`](../gateway/internal/optimizer/html.go)<br>[`internal/optimizer/safety.go`](../gateway/internal/optimizer/safety.go) | `PruneHTMLWithSafety` (drop `script`/`style`/`svg`/`head`/`iframe`/`template`/`noscript`, void tags, `<pre>`/`<textarea>`, selector attributes) + `InspectAndSanitizeText`, `IsHiddenStyle`, `WrapUntrustedContent`. |
| **JSON & Code Pruner** | [`internal/optimizer/json.go`](../gateway/internal/optimizer/json.go) | `MarshalNoEscape` (`SetEscapeHTML(false)`), `UnmarshalUseNumber`, `canonicalizeTools` (preserves schema structures & `cache_control`), `pruneAnyWithSafety`, indentation-safe `prunePlainText`. |
| **Semantic Folder** | [`internal/optimizer/fold.go`](../gateway/internal/optimizer/fold.go) | Stage 3 chunked `StateFolder` (`FoldHistory`) calling local `llama-server` (`:9931`) at tool-pair-safe boundaries with bounded SHA-256 summary cache (`512` entries). |
| **Pricing Service** | [`internal/pricing/pricing.go`](../gateway/internal/pricing/pricing.go) | Multi-vendor pricing rules (OpenAI, Anthropic, Gemini, DeepSeek, Qwen), `ParseUsageJSON`, `ComputeCostBreakdown` (blended cache-mix savings). |
| **Step Cache & Drift** | [`internal/stepcache/stepcache.go`](../gateway/internal/stepcache/stepcache.go) | Session-scoped SHA-256 canonical workflow hashing (`tool_call_id`-normalized) + top-3 cache-break detectors (`system_drift`, `tools_drift`, `prefix_mutation`). |
| **Proxy Controller** | [`internal/proxy/proxy.go`](../gateway/internal/proxy/proxy.go)<br>[`internal/proxy/usagetap.go`](../gateway/internal/proxy/usagetap.go) | Multi-provider reverse proxy (`/openai`, `/anthropic`, `/gemini`, `/openrouter`, default `/v1`), `X-Stenix-Key` auth, FNV-32a canary arm assignment, `recover()` fail-open wrapper, unbuffered SSE streaming (`FlushInterval: -1`), and `usageTapReadCloser`. |
| **Control Plane MVC** | [`internal/control/controller.go`](../gateway/internal/control/controller.go)<br>[`internal/control/report.go`](../gateway/internal/control/report.go)<br>[`internal/control/dashboard.html`](../gateway/internal/control/dashboard.html) | Control Plane HTTP Controller (`/healthz`, `/api/stats`, `/api/outcome`, `/api/report`, `/api/stepcache/reset`, `/dashboard`), CORS middleware, CSV/JSON report formatter, and `//go:embed` fallback HTML dashboard View. |

### `ui/` (Next.js 15 App Router)

| Layer | File | Responsibility |
| :--- | :--- | :--- |
| **Models** | [`lib/types.ts`](../ui/lib/types.ts) | TypeScript interfaces matching `/api/stats` (`ControlStatsResponse`, `MetricRow`, `CanaryReport`, `ArmSummary`). |
| **API Client** | [`lib/api.ts`](../ui/lib/api.ts) | `CONTROL_URL`, `fetchControlStats()`, `getReportUrl(format)` for clean HTTP separation. |
| **View Components** | [`components/dashboard/kpi-grid.tsx`](../ui/components/dashboard/kpi-grid.tsx)<br>[`components/dashboard/requests-table.tsx`](../ui/components/dashboard/requests-table.tsx) | Stateless presentational KPI cards, Canary Wilson rollback banner, safety/cache-break counters, and telemetry log table. |
| **Page Controller** | [`app/dashboard/page.tsx`](../ui/app/dashboard/page.tsx) | Polls `fetchControlStats()` every `2s`, handles refresh/connection errors, and renders dashboard components. |
| **Landing & Sandbox** | [`app/page.tsx`](../ui/app/page.tsx), [`components/hero-sandbox.tsx`](../ui/components/hero-sandbox.tsx), [`components/bento-sections.tsx`](../ui/components/bento-sections.tsx), [`components/shadow-audit-modal.tsx`](../ui/components/shadow-audit-modal.tsx), [`app/api/audit-request/route.ts`](../ui/app/api/audit-request/route.ts) | Marketing page, interactive before/after payload inspector, ROI calculator, and Shadow Audit request webhook route. |

---

## 2. End-to-End Request, Optimization & Telemetry Flows

### A. Proxy, Optimization & Control Plane Pipeline

```mermaid
flowchart TD
    UI_ONBOARD["Next.js Landing & Audit Modal (:3000)\nPOST /api/audit-request"] --> A
    A["AI Agent / SDK\nHeaders: X-Stenix-Key, X-Stenix-Session, X-Stenix-Task\nRoutes: /v1 | /openai | /anthropic | /gemini | /openrouter"] --> B{"GET /healthz or /readyz?"}

    B -- Yes --> B1["Return Local Health / Config JSON"]
    B -- No --> AUTH{"STENIX_GATEWAY_KEY\nvalid X-Stenix-Key?"}
    AUTH -- No --> B2["401 Unauthorized"]
    AUTH -- Yes --> ROUTE["directRequest\nStrip X-Stenix-* headers, clean /v1 join,\ninject provider auth key"]

    ROUTE --> CHK{"POST application/json\n<= MAX_BODY_BYTES (32 MB)?"}
    CHK -- No --> PASS["Forward Request Unchanged Upstream"]
    CHK -- Yes --> ARM["Assign Arm per Task\nFNV-32a(X-Stenix-Task) % 100 < STENIX_CANARY_PCT\nDefault: STENIX_MODE=shadow"]

    ARM --> OPT["runOptimizeSafely Goroutine\npanic recover() + outer timeout (foldTimeout + 300ms)"]
    OPT --> CHAT{"Contains tools / messages /\ninput[] / contents?"}
    CHAT -- No --> PASS
    CHAT -- Yes --> S1["Stage 1: canonicalizeTools\nunmarshalUseNumber + SetEscapeHTML(false)\nPreserve properties:{}, required:[], cache_control"]

    S1 --> S2["Stage 2: Multi-LLM Pruner + resultCache (32 MB)\nOpenAI Chat, Responses, Anthropic, Gemini"]
    S2 --> S2A["JSON: drop null/empty containers,\nkeep exact json.Number precision"]
    S2 --> S2B["HTML: strip script/style/svg & hidden DOM\n(impliedClose + openTags + fail-closed ErrorToken)\nKeep pre/textarea, spaces & STENIX_KEEP_ATTRS"]
    S2 --> S2C["Safety Scan (STENIX_SAFE=off|flag|sanitize)\nAll kept attrs + stripInvisible + phraseRe\nOptional <untrusted_web_content> wrapper"]
    S2 --> S2D["Plain Text / Code: preserve indentation,\ncollapse blank lines, scan invisible chars"]

    S2A & S2B & S2C & S2D --> S3CHK{"STENIX_FOLD=true\nAND Risky() == 0?"}
    S3CHK -- Yes --> S3["Stage 3: StateFolder.FoldHistory (:9931)\nTool-pair safe + SHA-256 cached + untrusted summary"]
    S3CHK -- No --> SC
    S3 --> SC["stepcache.Tracker.InspectRequest (session-scoped)\nRenumber tool_call_ids -> repeat-step hash\n+ system_drift, tools_drift, prefix_mutation"]

    SC --> SEND{"Active Arm AND\nNo Error/Timeout?"}
    SEND -- No (Shadow / Fail-Open) --> UP_RAW["Forward rawBody Upstream"]
    SEND -- Yes (Active) --> UP_OPT["Forward Optimized Body Upstream"]

    UP_RAW & UP_OPT --> TAP["Stream SSE Unbuffered (FlushInterval: -1)\nusageTapReadCloser parses prompt, cached,\ncache_creation & completion tokens + cost"]

    TAP --> CP["store.SQLiteStore (:9090)\nmetrics + outcomes + ComputeCostBreakdown\nWilson 95% CI Canary Rollback Check"]
    CP --> DASH["Next.js Dashboard (:3000/dashboard)\nFallback UI (:9090/dashboard)\nGET /api/stats & GET /api/report?format=csv|json"]
```

### B. Multi-Turn KV-Cache Locking & Canary Sequence

```mermaid
sequenceDiagram
    participant Agent as Agent / Task Runner
    participant Proxy as StenixProxy (:8080)
    participant Engine as Engine + StepCache
    participant LLM as Upstream LLM
    participant Ctrl as Control Plane (:9090)

    Note over Agent,Ctrl: Phase 1: Safe Shadow Audit (STENIX_MODE=shadow, STENIX_SAFE=flag)
    Agent->>Proxy: POST /openai/v1/chat/completions (X-Stenix-Task: t1, Turn 1 + Raw HTML)
    Proxy->>Engine: Stage 1 + Stage 2 prune & safety scan + StepCache inspect
    Engine-->>Proxy: Counterfactual pruned bytes + safety counts + repeat/break flags
    Proxy->>LLM: Forward original rawBody untouched
    LLM-->>Proxy: SSE / JSON response + usage (prompt_tokens, cached_tokens)
    Proxy-->>Agent: Unbuffered stream back (zero added TTFT)
    Proxy->>Ctrl: Async MetricEvent + UsageUpdate -> SQLite WAL

    Note over Agent,Ctrl: Phase 2: Per-Task Canary Rollout (STENIX_CANARY_PCT=20)
    Agent->>Proxy: Turn 2 (same X-Stenix-Task: t1)
    Proxy->>Proxy: Hash FNV-32a(t1) % 100 -> deterministic arm (ACTIVE or SHADOW)
    Proxy->>Engine: prefix_lock prunes Turn 2 once (Turn 1 prefix stays byte-identical)
    Proxy->>LLM: Forward pruned payload (KV-cache hit on Turn 1 prefix)
    LLM-->>Agent: Response + discounted cached_tokens usage
    Agent->>Ctrl: POST /api/outcome {"task_id": "t1", "success": true}
    Ctrl->>Ctrl: Update Wilson 95% CI per arm & compute rollback_recommended
```

---

## 3. Core Subsystems Deep Dive

### A. Routing & Upstream Auth Injection (`internal/proxy/proxy.go`)
- **Simultaneous routes:**
  - `/openai/...` → `OPENAI_UPSTREAM_URL` (default `https://api.openai.com`, `OPENAI_API_KEY`)
  - `/anthropic/...` → `ANTHROPIC_UPSTREAM_URL` (default `https://api.anthropic.com`, `ANTHROPIC_API_KEY`)
  - `/gemini/...` → `GEMINI_UPSTREAM_URL` (default `https://generativelanguage.googleapis.com`, `GEMINI_API_KEY`)
  - `/openrouter/...` → `OPENROUTER_UPSTREAM_URL` (default `https://openrouter.ai/api`, `OPENROUTER_API_KEY`)
  - Default unprefixed routes (`/v1/...`) → `UPSTREAM_URL` (`UPSTREAM_API_KEY`)
- **Path & Header Hygiene:** `joinTargetPath` avoids duplicate `/v1` when `UPSTREAM_URL` already ends with `/v1` or `/openai`. Proxy-control headers (`X-Stenix-Key`, `X-Stenix-Session`, `X-Stenix-Task`) are stripped before forwarding upstream.
- **Per-provider Auth Format:** Injects `x-api-key` for Anthropic, `x-goog-api-key` for native Gemini, and `Authorization: Bearer ...` for OpenAI/OpenRouter/Gemini-OpenAI-compat. Set `FORCE_UPSTREAM_KEY=true` to overwrite dummy SDK keys.

### B. KV-Cache-Safe Optimization & Web Safety (`internal/optimizer/`)
1. **Non-chat bypass:** Requests lacking `tools`, `messages`, `contents`, or array-of-objects `input` (e.g., `/v1/embeddings`) return `rawBody` unchanged (`Bypassed: true`).
2. **Stage 1 — `canonicalizeTools`:** Parses JSON with `UnmarshalUseNumber` (`dec.UseNumber()`) so 64-bit integer IDs (like `9007199254740993`) never round through `float64`, sorts object keys alphabetically, preserves `"properties": {}`, `"required": []`, and Anthropic `"cache_control"`, and serializes with `MarshalNoEscape` (`SetEscapeHTML(false)`) to prevent `<` / `>` / `&` expansion to `\u003c` / `\u003e` / `\u0026`.
3. **Stage 2 — `prefix_lock` Pruning + HTML Safety:**
   - Prunes tool outputs (`role: "tool"`, OpenAI Responses `function_call_output`, Anthropic `tool_result`, Gemini `functionResponse`) once upon arrival so older turns stay byte-identical across subsequent turns.
   - **HTML Pruner (`PruneHTMLWithSafety`):**
     - Drops non-content tags (`script`, `style`, `svg`, `noscript`, `head`, `iframe`, `template`) using `impliedClose` + visible `openTags` tracking so malformed HTML (`<li hidden>x<li>keep` or stray ancestor closings) cannot corrupt DOM depth.
     - Detects hidden subtrees via `hidden`, `<input type="hidden">`, inline CSS (`display:none`, `visibility:hidden`, `opacity:0`, `font-size:0`, `color:transparent`, `rgba(0,0,0,0)`, `transform:scale(0)`, `max-height:0;overflow:hidden`, `height:0;overflow:hidden`, off-screen `position`/`text-indent`, `clip`/`clip-path`), and opt-in `aria-hidden` (`STENIX_DROP_ARIA_HIDDEN=true`).
     - In `sanitize` mode, HTML `ErrorToken` (e.g., unclosed `<div hidden>payload`) **fails closed** by discarding the remaining hidden tail and incrementing `Fallbacks`.
     - Scans **every retained attribute** (`allowedAttrs` + `STENIX_KEEP_ATTRS`) and visible text using invisible-Unicode stripping (`stripInvisible`) + a single compiled whitespace-tolerant regex (`phraseRe`), avoiding UTF-8 byte-index drift on multi-byte Unicode lowercase forms (e.g., `U+0130`).
     - Preserves `<pre>`/`<textarea>` formatting (`preDepth`) and inline element spacing (`pendingSpace` + `blockTags`), and skips JSX/code snippets (`looksLikeCode` + `htmlTagRe`).
   - **Bounded Deduplication Cache:** `resultCache` (`1024` entries, `32 MB` total bytes) prevents re-scanning identical repeated tool strings across turns and keeps safety dashboards reporting **unique pages with findings**.
4. **Stage 3 — Chunked Semantic Folding (`StateFolder`):**
   - Disabled by default (`STENIX_FOLD=false`) to avoid downloading a ~1 GB GGUF model on first boot.
   - When enabled, skips folding whenever `Safety.Risky() > 0` (`InvisibleChars + SuspiciousPhrases`), respects tool-pair boundaries, caches summaries by SHA-256 (`seed: 42`), wraps folded summaries with `WrapUntrustedContent`, and honors `FOLD_TIMEOUT_MS` (default `1500ms`).

### C. Session-Scoped Step Cache & Cache-Break Detectors (`internal/stepcache/`)
- **Privacy Guarantee:** Stores **64-char SHA-256 hashes only** in a per-session ring map (`STEP_CACHE_SIZE=4096`), scoped by `X-Stenix-Session` (or SHA-256 hash of caller auth token / client IP).
- Sequential `tool_call_id` / `call_id` normalization (`call_0`, `call_1`, ...) makes repeated identical steps detectable even when provider call IDs change across runs.
- Detects three app-side bugs that silently destroy provider prompt caches:
  1. `system_drift` — system/developer instructions changed within the same session (e.g., dynamic timestamp in system prompt).
  2. `tools_drift` — canonical tool schema array changed mid-session.
  3. `prefix_mutation` — historical prefix hashes diverged from earlier turns in the same session.

### D. Pricing, Blended Savings & Canary Statistics (`internal/pricing/`, `internal/store/`, `internal/control/`)
- **Usage Extraction:** `usageTapReadCloser` inspects JSON and SSE `data:` chunks on the fly (including OpenAI Responses `response.usage`, Anthropic `message_start`/`message_delta`, and Gemini `usageMetadata`).
- **Blended Savings Math:** Computes baseline cost (`BaselineInputUSD`) and actual cost (`ActualInputUSD`) using prefix-matched rates (`gpt-5`, `gpt-4.1`, `gpt-4o`, `o1`/`o3`/`o4`, `claude-opus-5`/`claude-sonnet-5`/`claude-4`/`3.x`, `gemini-2.5`/`2.0`/`1.5`, `deepseek`, `qwen-2.5`). Pruning savings scale by observed cache mix `h = cached_tokens / prompt_tokens` (`input*(1-h) + cachedRead*h`) so ROI numbers are not overstated when KV caching is active.
- **Wilson 95% Confidence Rollback:** `ComputeCanaryReport` tracks per-arm (`ACTIVE` vs `SHADOW`) outcome counts, mean token cost, and task success rate, flagging `rollback_recommended: true` when `ACTIVE` upper 95% Wilson bound falls below `SHADOW` lower 95% bound (once both arms have at least 5 outcomes).

---

## 4. API & Configuration Reference

### Gateway HTTP Endpoints

| Port | Endpoint | Method | Auth (`X-Stenix-Key`) | Purpose |
| :--- | :--- | :--- | :--- | :--- |
| `:8080` | `/v1/...`, `/openai/...`, `/anthropic/...`, `/gemini/...`, `/openrouter/...` | `POST` / any | If `STENIX_GATEWAY_KEY` set | Multi-provider LLM reverse proxy + optimizer |
| `:8080` | `/healthz`, `/readyz` | `GET` | Open (for healthchecks) | Process liveness & active configuration status |
| `:9090` | `/healthz` | `GET` | Open | Control Plane health status |
| `:9090` | `/api/stats` | `GET` | If `STENIX_GATEWAY_KEY` set | Aggregates, cache breaks, repetition rate, canary report & last 50 requests |
| `:9090` | `/api/outcome` | `POST` | If `STENIX_GATEWAY_KEY` set | Records task outcome `{"task_id":"...","success":true}` for Canary Wilson check |
| `:9090` | `/api/report?format=json\|csv` | `GET` | If `STENIX_GATEWAY_KEY` set | Exports aggregate metrics, safety breakdown & canary summary |
| `:9090` | `/api/stepcache/reset` | `POST` | If `STENIX_GATEWAY_KEY` set | Clears in-memory session step-cache hashes |
| `:9090` | `/dashboard` | `GET` | Open HTML View | Embedded fallback Control Plane UI |

### Environment Variables (`gateway/.env`)

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` / `CONTROL_PORT` | `8080` / `9090` | Data-plane proxy port & Control Plane port |
| `PROXY_BIND_IP` | `127.0.0.1` | Host IP binding in Docker Compose (set `STENIX_GATEWAY_KEY` before using `0.0.0.0`) |
| `STENIX_GATEWAY_KEY` | *(empty)* | Shared auth secret validated in constant time via `X-Stenix-Key` |
| `STENIX_UI_ORIGIN` | `http://localhost:3000` | Allowed CORS origin for `:9090` endpoints |
| `UPSTREAM_URL` | `https://openrouter.ai/api` | Fallback upstream for unprefixed paths |
| `STENIX_MODE` | `shadow` | `shadow` (forward raw request, measure savings) or `active` (send optimized request) |
| `STENIX_CANARY_PCT` | `0` | Percentage (`0–100`) of `X-Stenix-Task` IDs assigned to `ACTIVE` |
| `STENIX_CACHE_MODE` | `prefix_lock` | `prefix_lock` (prune on arrival, KV-cache immutable) or `windowed` |
| `STENIX_KEEP_RECENT` | `3` | Recent turns kept untouched in `windowed` / folding modes |
| `STENIX_SAFE` | `flag` | `off`, `flag` (count findings only), or `sanitize` (drop hidden DOM, strip invisible chars, neutralize phrases) |
| `STENIX_UNTRUSTED_LABEL` | `false` | Wrap pruned tool outputs in `<untrusted_web_content>` tags (escapes inner close tags) |
| `STENIX_DROP_ARIA_HIDDEN` | `false` | Opt-in to treat `aria-hidden="true"` subtrees as hidden |
| `STENIX_KEEP_ATTRS` | *(empty)* | Comma-separated extra DOM attributes to keep & safety-scan (e.g. `data-testid,class`) |
| `STENIX_STEP_CACHE` / `STEP_CACHE_SIZE` | `true` / `4096` | Enable session-scoped hash repeat tracking & cache-break detectors |
| `STENIX_FOLD` / `SKIP_MODEL_DOWNLOAD` | `false` / `true` | Enable local `Qwen2.5-1.5B` CPU folding via `llama-server` (`:9931`) |
| `STENIX_DB` | `./stenix.db` | SQLite WAL file path (stores counts & hashes only — zero prompt text) |
| `MAX_BODY_BYTES` | `33554432` (32 MB) | Maximum inspected request payload size before pass-through |

---

## 5. Security & Correctness Fixes Applied (Summary)

- **B1–B7 Safety & Wire Integrity:** Fail-closed unclosed hidden HTML tags, `MarshalNoEscape` + `UnmarshalUseNumber` wire size & 64-bit ID preservation, `Risky()` fold gating (benign hidden UI no longer disables folding), zero-width Unicode stripping + UTF-8-safe regex phrase neutralization, full kept-attribute scanning, expanded hidden CSS rules (`color:transparent`, `transform:scale(0)`, `max-height:0;overflow:hidden`).
- **R1–R9 Hardening & Reliability:** `recover()` fail-open wrapper in proxy optimization, `ControlPlane`/`SQLiteStore` shutdown lock safety, `X-Stenix-Key` constant-time auth & `PROXY_BIND_IP=127.0.0.1` safe default, restricted CORS (`STENIX_UI_ORIGIN`), session-scoped `StepCache`, blended cache-mix pricing, and latest OpenAI/Anthropic/Gemini model pricing tables.
- **Verification Coverage:**
  - All 5 Go package test suites (`internal/optimizer`, `internal/pricing`, `internal/stepcache`, `internal/control`, `internal/proxy`) plus `go vet ./...`, fuzz seeds (`FuzzPruneHTML`), and `go build ./cmd/stenix` pass.
  - Docker multi-stage build ([`gateway/Dockerfile`](../gateway/Dockerfile)) compiles static `stenix` binary and runs `stenix-gateway` cleanly on `:8080` and `:9090`.
  - Next.js production build (`npm run build` in `ui/`) compiles with zero TypeScript/lint errors and serves `/`, `/dashboard`, and `/api/audit-request`.
