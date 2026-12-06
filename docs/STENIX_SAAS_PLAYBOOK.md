# Stenix SaaS Playbook: Productization, Target Market & Technical Roadmap

> **Purpose:** Guide for turning the `stenix` monorepo (`gateway/` + `ui/`) into a commercial B2B SaaS or licensed VPC product—covering customer onboarding, target business segments, sales wedge, pricing, and the exact engineering gaps to close before multi-tenant launch.

---

## 1. How Customers Use Stenix as a SaaS (2 Deployment Models)

Because Stenix sits directly in the path of customer prompts, source code, and PII, B2B buyers fall into two distinct trust profiles. Supporting **both** models with the same Go gateway maximizes your addressable market:

### Model A: Managed Cloud SaaS (Fastest Self-Serve Onboarding)
Best for startups, indie SaaS builders, and AI automation agencies that want zero DevOps overhead:
1. The customer signs up on your web portal and receives a **Stenix Gateway Key** (e.g., `stenix_live_xxx`).
2. They save their upstream provider API key(s) in your dashboard—or pass them through per request.
3. They change **one environment variable** in their agent or SDK:
   ```bash
   # OpenAI / OpenAI-compatible SDKs:
   export OPENAI_BASE_URL="https://proxy.yourstenix.com/openai/v1"

   # Anthropic SDKs:
   export ANTHROPIC_BASE_URL="https://proxy.yourstenix.com/anthropic"

   # Google Gemini / OpenRouter:
   # https://proxy.yourstenix.com/gemini
   # https://proxy.yourstenix.com/openrouter/v1
   ```
4. Live token savings, payload reduction, and latency overhead appear on their hosted Stenix dashboard immediately.

### Model B: Self-Hosted VPC / "BYOC" License (Higher ACV for Enterprise)
Best for fintech, healthtech, legaltech, and enterprise engineering teams with strict zero-egress compliance requirements:
1. The customer deploys your Docker container (`gateway/docker-compose.yml`) inside their own AWS, GCP, or Azure VPC.
2. **Prompts never leave their VPC.**
3. The gateway sends **only** aggregate, prompt-free counters (`tokens_saved`, `orig_bytes`, `pruned_bytes`, request counts, license heartbeat) to your SaaS control plane for billing and fleet visibility.

---

## 2. Which Businesses to Target First (Highest Pain & ROI)

Avoid targeting simple single-turn chatbots (`1 prompt → 1 reply`), which have minimal historical bloat. Focus on companies running **multi-turn autonomous agent loops** with large tool outputs:

| Target Segment | Why They Bleed LLM Tokens | How Stenix Helps |
| :--- | :--- | :--- |
| **Browser & Web-Automation Agents** *(QA testing bots, RPA, web scraping, checkout/booking agents)* | Every step captures 20–100 KB of raw DOM HTML (`<script>`, `<style>`, `<svg>`, Tailwind `class="..."`, `data-*`) and resends it across 10–30 turns. | `pruneHTML` (`gateway/engine.go`) removes scripts, styles, SVGs, and decorative attributes while keeping `<input/>`, `<button>`, `id`, `name`, `href`, and `aria-label`. |
| **Vertical B2B SaaS with Embedded Copilots** *(CRM, ERP, e-commerce ops, support automation)* | Agents call internal REST/GraphQL APIs that return verbose JSON payloads packed with `null`, `""`, `{}`, and `[]` fields. | `pruneAny` strips empty fields and whitespace on arrival while `STENIX_CACHE_MODE=prefix_lock` keeps historical turns byte-immutable for provider KV-caches. |
| **AI Coding, DevOps & Incident-Response Agents** *(CI triage, log analyzers, PR reviewers)* | Agents execute 10–25 file reads, terminal commands, and API lookups; context quickly expands to 50K–150K+ tokens per run. | `prunePlainText` preserves code indentation and newlines, `prefix_lock` protects prompt caches, and chunked `FoldHistory` (`gateway/fold.go`) compacts stale history without breaking tool pairing. |
| **AI Development Agencies & Studios** | Agencies build and host agents for multiple clients on fixed retainers; unoptimized API bills directly erode agency profit margins. | One Stenix gateway simultaneously routes `/openai`, `/anthropic`, `/gemini`, and `/openrouter` workloads. |

### Ideal Prospect Profile (Outbound Filter)
- **Monthly LLM API Spend:** `$3,000 – $50,000+/mo` across OpenAI, Anthropic, Gemini, or OpenRouter.
- **Architecture:** Multi-turn tool calling using LangGraph, CrewAI, AutoGen, Playwright / Browser-Use, or custom agent loops.
- **Buying Signal:** Teams discussing high prompt costs, slow TTFT, or context window limits.

---

## 3. Best Sales Wedge: The "48-Hour Shadow Audit"

Asking a business to let a new proxy rewrite production prompts on day one creates adoption friction. Instead, lead with **Shadow Mode** (`STENIX_MODE=shadow`, already implemented in `gateway/proxy.go`):

1. **The Offer:**
   > *"Point your staging or production agent at Stenix in read-only Shadow Mode for 48 hours. Your exact original payloads are forwarded upstream untouched—zero risk to agent accuracy—and you get an audit showing the exact `%` and `$` you would save in Active Mode."*
2. **Why It Converts:**
   - **Zero production risk** during evaluation.
   - Replaces generic marketing claims with **hard numbers from the customer's own traffic**.
   - Once the dashboard proves concrete savings (e.g., *"38% payload reduction across 12,000 agent calls"*), switching `STENIX_MODE=active` becomes a straightforward ROI decision.

---

## 4. SaaS Pricing Models

| Model | Structure | Best For |
| :--- | :--- | :--- |
| **Base + % of Verified Savings** *(Modeled in `ui/components/bento-sections.tsx`)* | e.g., `$299/mo + 10% of verified API savings` (capped at `$2,500/mo`). | Mid-market teams—CFOs approve easily because net cash flow is strictly positive. |
| **Free Audit + Usage Tiers** | **Audit:** Free 14-day Shadow Mode.<br>**Starter:** `$99–$199/mo` (up to 50M input tokens/mo).<br>**Growth:** `$499/mo` (up to 300M tokens/mo + multi-provider routing).<br>**Enterprise:** `$1,500+/mo` (Self-hosted VPC container + license key). | Predictable self-serve SaaS onboarding and recurring MRR. |

---

## 5. Technical Checklist: Turning This Repo Into a Multi-Tenant SaaS

The current repository is a **single-tenant gateway + local dashboard**. Before onboarding multiple independent businesses onto a hosted cloud deployment, close these gaps:

1. **Tenant Authentication & Key Management (`gateway/proxy.go`, `gateway/control.go`):**
   - Issue per-tenant Stenix keys (e.g., `stenix_live_...` via `Authorization` or `X-Stenix-Key`) and reject/authenticate requests per tenant.
   - Add user authentication (e.g., Clerk, Auth.js, or Supabase Auth) in `ui/` and require bearer/session auth on `/api/stats` (currently unauthenticated with `Access-Control-Allow-Origin: *`).
2. **Tenant Isolation in Storage (`gateway/control.go`):**
   - Add `tenant_id` to the `metrics` table and all aggregate queries.
   - Keep single-node SQLite (`modernc.org/sqlite`) for single-tenant VPC deployments, and migrate hosted multi-replica telemetry to **Postgres** (or Timescale/ClickHouse).
3. **Zero-Prompt-Retention Compliance Positioning:**
   - Stenix already stores **only metadata** in `metrics` (`ts, path, provider, mode, orig_bytes, pruned_bytes, tokens_saved, overhead_ms, folded`)—no prompt or completion text is persisted. Document this as a core security feature.
4. **Model-Aware Cost & Real Provider Usage Reconciliation (`gateway/engine.go`, `gateway/proxy.go`):**
   - Today `engine.go` estimates savings as `(OriginalBytes - PrunedBytes) / 4` and `control.go` uses a blended `$3.00 / 1M` rate.
   - Add a per-model pricing table (`gpt-4o`, `claude-3-7-sonnet`, `gemini-2.5-flash`, etc.) and optionally parse upstream `usage` / `cache_read_input_tokens` fields from responses to report **provider-verified savings and KV-cache hit rates**.
5. **Billing & Metering:**
   - Stream hourly/daily per-`tenant_id` rollups (`tokens_saved`, `requests`) to Stripe Billing Meters.
6. **UI Funnel Alignment (`ui/app/page.tsx`, `ui/components/bento-sections.tsx`):**
   - Connect the `"Deploy Shadow Audit"` CTA button in `ui/components/bento-sections.tsx` to a real onboarding modal, API-key generator, or booking flow, and align license/tier copy (`Apache 2.0 Core` vs `Stenix Pro`).

---

## 6. Go-To-Market Launch Plan (First 5 Clients)

1. **Wire the Shadow Audit Onboarding Flow:** Turn the landing page CTA into a working signup + 1-line base URL setup (or Docker command).
2. **Add Model-Accurate Pricing & Cache-Hit Telemetry:** Make the dashboard show exact dollar savings per model so audit reports are finance-ready.
3. **Run Targeted Outbound:** Reach out to 20–30 founders/AI engineers building browser agents, QA automation tools, or multi-step B2B copilots offering a **free 48-Hour Shadow Audit** with zero payload mutation risk.


1. Wire the "Deploy Shadow Audit" CTA in ui/ to a real onboarding modal/form (or Cal.com + 3-step Docker command).
  2. Add model-aware cost calculation + provider usage / cache-hit tracking from upstream responses so your dashboard proves real provider-billed dollars
  saved.
  3. Outreach to 20–30 founders/engineers building browser agents or multi-step AI workflows offering a free 48-Hour Shadow Audit with zero prompt mutation
  risk.