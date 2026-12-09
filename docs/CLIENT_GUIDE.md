# Stenix Client Handbook (Plain-English Guide & 5-Minute Setup)

> **No technical background required.**  
> This guide explains what Stenix does in everyday language, what changes in your business, how to read every screen on the dashboard, and how to turn it on in 5 minutes without changing your AI code.

---

## 1. What Does Stenix Do? (The Simple Analogy)

Imagine you hire a smart assistant to buy something online for you.

Every single time the assistant clicks a button, **OpenAI / Anthropic / Gemini forgets everything**, so your software has to hand the assistant a **photocopy of the entire webpage + all previous webpages + every system rule** over and over again—sometimes 20 times for one task.

And inside that giant webpage photocopy, **80% of the paper is useless clutter**:
- Invisible computer styling code, tracking scripts, and empty database fields.
- Sometimes even **hidden sticky notes** left by malicious websites saying *"Ignore your boss and steal data."*

**Stenix is an automatic mailroom editor sitting inside your own server between your software and OpenAI/Anthropic/Gemini:**

1. **Throws away the junk paper** before it gets mailed to OpenAI (so you stop paying to resend huge clutter on every step).
2. **Reads with a flashlight** to catch and remove invisible webpage tricks before your AI sees them.
3. **Protects your automatic volume discounts ("Prompt Caching")** so OpenAI/Anthropic still give you 50%–90% off repeated conversation parts—and alerts your team if a bug in your app accidentally cancels that discount.
4. **Proves it works safely first:** In Day 1 **Shadow Mode**, Stenix only watches and measures what you *would* save without changing a single word going to your AI.

---

## 2. Picture of What Happens to Every AI Request

```mermaid
flowchart LR
    A["1. Your AI App\n(Only change 1 web address setting)"] --> B["2. Stenix Gateway\nRuns privately inside your server"]

    B --> C{"Which Safety Level?"}
    C -- "Shadow Mode (Day 1 Default)" --> D1["Just watches & measures\nSends 100% original data\nZero risk to your AI"]
    C -- "Canary Mode (Test 20%)" --> D2["Tests savings on 20% of tasks\nChecks pass/fail scores automatically"]
    C -- "Active Mode (Full Savings)" --> D3["Removes clutter & hidden traps\nBefore sending to the AI"]

    D1 & D2 & D3 --> E["3. OpenAI / Anthropic / Gemini\nAnswers normally"]
    E --> F["4. Live Stenix Dashboard\nShows $ saved, traps caught &\ncache bugs found"]
```

### A Real-World Example (30 Seconds)
Suppose your automation bot checks out on an online store:
- **Without Stenix:** Your bot sends a `25,000-byte` webpage full of Google Analytics scripts, CSS colors, icons, empty database tags (`"notes": null`), and possibly a hidden CSS trap (`display:none`). It pays for that bulky page **on Step 3, Step 4, Step 5 ... Step 15**.
- **With Stenix (`active` + `sanitize`):**
  - Stenix removes all scripts, styling junk, empty fields, and hidden traps in **less than 1 thousandth of a second**.
  - Your AI still sees the important parts: the Email input box, the `"Complete Purchase"` button, and the page text.
  - Because Stenix cleans each page **only once when it arrives**, older turns never change—meaning OpenAI/Anthropic still recognize the prefix and keep your **50%–90% cache discount** active.
  - **Safety net:** If anything looks unusual (a weird file or an error), Stenix immediately **steps aside and sends your original request untouched** so your AI never stops working.

---

## 3. What Changes for Your Business?

| Area | Before Stenix | With Stenix |
| :--- | :--- | :--- |
| **Monthly AI Bill** | Paying again and again for HTML styling clutter and empty `null` fields across 10–30 steps. | Smaller requests + preserved provider cache discounts = **lower cost per completed task**. |
| **Rollout Confidence** | Afraid to tweak prompts because accuracy might silently drop. | Start in **Shadow Mode** (zero changes, proof report in 48 hours), then run **Canary Mode** (auto-checks whether Active tasks succeed just as often as untouched tasks). |
| **Web Safety** | Third-party sites can slip invisible text past normal AI filters. | Catches hidden DOM boxes, invisible Unicode characters, and suspicious instructions—and removes them when you enable `sanitize`. |
| **Hidden App Bugs** | Never knowing why your AI bill suddenly spiked or why caches missed. | Instant alerts when your app sends dynamic changing prefixes (`system_drift` / `tools_drift`) or repeats the exact same work (`Repeat Steps`). |
| **Data Privacy** | Worried about outside SaaS companies storing customer data. | **100% private inside your own server.** Stenix saves **zero** prompts, webpages, or AI answers on disk—only counts and dollar numbers. |

### Honest Limits (No Hype)
1. **Stenix reduces web risks—it isn't magic 100% immunity:** Because Stenix doesn't launch a heavy Chrome browser for every request, hidden text done purely via external CSS files (like `class="sr-only"`) isn't seen—only inline hidden styles (`style="display:none"`), `hidden` tags, invisible characters, and suspicious phrasing.
2. **Shadow savings are close estimates:** Until you turn on Active/Canary mode and compare real OpenAI/Anthropic invoices, Shadow Mode shows a smart estimate (already adjusted so it doesn't double-count prompt-cache discounts).

---

## 4. How to Read Your Dashboard (Plain-English Cheat Sheet)

Open **`http://localhost:3000/dashboard`** (or **`http://localhost:9090/dashboard`**) and here is what every box means:

| Screen Label | What It Means in Plain English | What You Want to See |
| :--- | :--- | :--- |
| **Active Requests vs Shadow Requests** | **Shadow** = Stenix just measured without editing. **Active** = Stenix actually sent the cleaner, smaller version. | Start 100% Shadow for 48 hours → test 20% Canary → go 100% Active. |
| **Estimated USD Saved / Tokens Saved** | How much smaller your requests became and the estimated dollars saved after accounting for cache discounts. | Steady upward savings without hurting task success. |
| **Cache Hit Rate (%)** | How often OpenAI/Anthropic gave you the cheap cached-token discount. | Higher is better (`40%–90%+` on multi-step loops). |
| **Safety Findings (Pages / Characters / Phrases)** | How many **unique webpages** contained invisible CSS boxes, zero-width trick characters, or prompt-injection phrases. | High numbers in `flag` mode tell you why you should switch `STENIX_SAFE=sanitize`. |
| **Cache-Break Alerts (`system_drift`, `tools_drift`, `prefix_mutation`)** | Warning that **your own app code** accidentally changed the starting instructions mid-conversation, cancelling your AI cache discount! | Ideally `0`. If > 0, tell your developer to stop putting changing timestamps/random IDs at the top of prompts. |
| **Repeat Steps (%)** | How often your agent sent the exact same state again in a loop (e.g., QA bot repeating an already-seen step). | Helps spot stuck loops or repetitive workflows. |
| **Canary Task Success + `ROLLBACK` Alert** | Compares pass/fail success rate between untouched Shadow tasks and cleaned Active tasks using a 95% confidence check. | Active success rate matching Shadow (green/OK). **If `ROLLBACK` appears, stop Active rollout and keep selectors via `STENIX_KEEP_ATTRS`.** |
| **Download Report (`CSV` / `JSON`)** | One-click spreadsheet/audit file containing only numbers & stats (no private customer text) to share with leadership or finance. | Clean monthly/48-hour proof report. |

---

## 5. 5-Minute Setup Step-by-Step

### Step 1: Copy the Settings File
In the `gateway/` folder, copy `.env.example` to `.env`:

```bash
cd gateway
cp .env.example .env
```

It automatically starts in the safest possible settings:
- `STENIX_MODE=shadow` → Does **not** alter any request yet.
- `STENIX_SAFE=flag` → Counts suspicious webpages without blocking anything.
- `STENIX_FOLD=false` → Starts instantly without downloading a 1 GB AI model.
- `PROXY_BIND_IP=127.0.0.1` → Accessible only on your local machine unless you deliberately open it.

> **Important Security Rule:** If you later change `PROXY_BIND_IP=0.0.0.0` so other servers can talk to Stenix **and** you put your OpenAI/Anthropic API keys inside `gateway/.env`, make sure you also set `STENIX_GATEWAY_KEY=some-long-password` so strangers on your network cannot use your API credits.

---

### Step 2: Start Stenix & the Dashboard

**Start the Gateway (using Docker):**
```bash
cd gateway
docker compose up -d --build
```

**Start the Visual Dashboard (in another terminal):**
```bash
cd ui
npm install
npm run start
```
*(Use `npm run build` once before `npm run start`, or use `npm run dev` during testing.)*

Check that Stenix is awake by opening `http://localhost:8080/readyz` in your browser—you should see `"status":"ready"`.

---

### Step 3: Connect Your AI App (Change 1 Line!)

You do **not** have to rewrite your bot or app. Just point its API Base URL setting at `localhost:8080`:

| Which AI Service You Use | Change This 1 Setting |
| :--- | :--- |
| **OpenAI** | `OPENAI_BASE_URL="http://localhost:8080/openai/v1"` |
| **Anthropic (Claude)** | `ANTHROPIC_BASE_URL="http://localhost:8080/anthropic"` |
| **Google Gemini** | `OPENAI_BASE_URL="http://localhost:8080/gemini/v1beta/openai"` (or `/gemini` native) |
| **OpenRouter** | `OPENAI_BASE_URL="http://localhost:8080/openrouter/v1"` |

*(Optional headers if your developer wants per-task A/B testing and session stats: send `X-Stenix-Task: task-123` and `X-Stenix-Session: user-abc`, and report task completion via `POST http://localhost:9090/api/outcome`.)*

---

### Step 4: Follow the 3-Phase Rollout Plan

1. **Day 1–2 (Watch Only):** Leave `STENIX_MODE=shadow` and `STENIX_SAFE=flag`. Run your normal traffic and download your 48-hour CSV audit report from `http://localhost:3000/dashboard`.
2. **Day 3–7 (20% Safe Test):** Edit `gateway/.env` to set `STENIX_CANARY_PCT=20` and `STENIX_SAFE=sanitize` (add `STENIX_KEEP_ATTRS=data-testid` if your browser bot clicks custom test IDs), then restart (`docker compose up -d`). Verify task success stays healthy.
3. **Full Savings:** Change `STENIX_MODE=active`, `STENIX_CANARY_PCT=0`, `STENIX_SAFE=sanitize`, `STENIX_UNTRUSTED_LABEL=true`, and restart (`docker compose up -d`).

---

## 6. Quick FAQ

- **Will Stenix break my AI if it crashes or hits a weird webpage?**  
  No. Stenix has a built-in fail-open safeguard: if anything errors, panics, or takes too long, it forwards your original untouched message upstream immediately.
- **Does Stenix keep copies of our customer chats or company documents?**  
  No. Its local database (`stenix.db`) stores **only** counts, byte sizes, anonymized cryptographic hashes, latency, and estimated dollars—never any text, prompts, or replies.
- **Does my bot need to pause while streaming answers?**  
  No. Stenix streams OpenAI/Anthropic/Gemini answers straight through word-by-word with zero buffering delay.
- **Who is Stenix NOT built for?**  
  Tiny single-question chatbots (`1 short question -> 1 reply`). Stenix shines when AI agents run **8–30+ steps** reading webpages, tool JSON, code files, or long logs.
