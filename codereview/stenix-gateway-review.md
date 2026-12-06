# Stenix gateway review (uploaded `gateway.zip`, December 6, 2026)

Review against the current MVP: **cheaper, safer, less repetitive browser-agent calls, with a verified-savings report.**

## How this was checked

| Step | Result |
| :-- | :-- |
| Read every Go file (`engine.go`, `safety.go`, `stepcache.go`, `proxy.go`, `control.go`, `fold.go`, `pricing.go`, `main.go`, tests, Docker files) | Done |
| Built `engine.go`, `safety.go`, `stepcache.go`, `fold.go`, `pricing.go` in a Go 1.22 sandbox and ran your tests | **21 pass**, including the fuzz seed. |
| Fuzzed `FuzzPruneHTML` for 25 s on the patched code | Clean (about 108k executions) |
| Wrote 7 regression tests for the bugs below | **All 7 fail on your uploaded code, all pass on the patched code** |
| Proxy and control-plane tests (3 tests) | **Not run.** The sandbox cannot fetch the SQLite driver. Run `go test ./...` yourself. |
| Go version | Sandbox used 1.22. Your `go.mod` says 1.27. Re-run on your toolchain. |

Items in Part 2 were **run and reproduced**. Items in Part 3 come from **reading the code** and need your confirmation.

---

## Verdict

The safety work is in good shape: the visibility pass, hidden-input handling, implicit-close handling, the result cache, and a regression test for most of the earlier review items are all there. But I found **seven reproducible bugs**, two of which affect the credibility of your benchmark, and **several MVP items are still missing**, most importantly the canary mode and the task-success hook. Fix Part 2 first, then Part 3, then build the missing MVP pieces in Part 4.

## Part 1: What is already right

- Hidden-element handling reads attributes before stripping them, handles `<li hidden>` and similar via implied end tags (`popImplied`), and scans hidden text for payloads.
- Text is escaped (`escapeText`), the wrapper cannot be closed from inside, and `pre` and `textarea` content is preserved.
- Findings are deduplicated by content hash (`resultCache`), and a separate `HistoryFindings` value keeps folding decisions stable across turns.
- Step cache stores SHA-256 hashes only, is bounded, and normalizes tool-call IDs.
- Privacy holds: telemetry rows store counts, tokens, bytes and costs, not page text.
- Tests cover the earlier review points, and the fuzz corpus shows fuzzing was actually run.
- Performance is fine: 2.8 MB of HTML pruned in about 65 to 90 ms in the sandbox.

---

## Part 2: Verified bugs (each reproduced, each fixed in the patch)

| ID | Severity | Problem | Evidence from the run | Fix |
| :-- | :-- | :-- | :-- | :-- |
| B1 | High | **Sanitize mode can be bypassed.** An unterminated hidden element triggers a fallback that re-runs in flag mode, which forwards the hidden payload. A page can do this on purpose with `<div hidden>payload` and no closing tag, or `<section><div hidden>payload</section>`. | Both inputs leaked `ignore previous instructions...` in the output. | Track visible open tags. A stray end tag that closes a visible ancestor now ends the hidden subtree (as a browser would). An unterminated hidden element now **fails closed** (drops to end of input, counts a fallback) instead of falling back to flag mode. |
| B2 | High | **Payload inflation and number rounding.** `json.Marshal` escapes `<`, `>` and `&` as `\u003c` and friends (6 bytes each), so pruned HTML can be *larger* on the wire than the original. Your byte-based "payload cut" and `ApproxSaved` become wrong or zero. Also, decoding into `any` turns large integers into float64, so `"seed": 9007199254740993` became `...992`. | `pruned (351) larger than original (291)` on a tiny HTML example, and seed changed. | Decode with `UseNumber`, encode with `SetEscapeHTML(false)` (new `marshalNoEscape` and `unmarshalUseNumber` helpers, used everywhere the payload or tool JSON is marshaled). |
| B3 | Medium | **Folding is effectively off for real pages.** `HistoryFindings` uses `Total()`, which includes ordinary hidden UI (modals, menus, `display:none` blocks, present on most real pages). One such element disables folding for the whole conversation. | `<div hidden>Menu</div>` gave `HistoryFindings = 1`. | New `Risky()` counts only invisible characters and injection phrases. Folding is gated on that. |
| B4 | Medium | **Zero-width characters evade detection in flag mode.** In flag mode the scan runs on the unstripped text, so `ig\u200bnore previous instructions` was not matched. | `SuspiciousPhrases = 0`. | Phrase matching always runs on a copy with invisible characters removed. |
| B5 | Medium | **Neutralization drifts on some Unicode.** It finds an index in `ToLower(out)` and applies it to `out`. Lowercasing `U+0130` changes the byte length, so replacements land in the wrong place and break UTF-8. | Output was `İİİİ\xc4[stenix:filtered]ructions` (invalid UTF-8, part of the phrase left). | One case-insensitive regex (`phraseRe`) used for both detection and replacement, tolerant of any whitespace between words. |
| B6 | Medium | **Only five attributes are scanned.** `href`, `id`, `name`, `action`, `role` and others are kept in output but never scanned. | `SuspiciousPhrases = 0` for a payload in `href` and `name`. | All kept attributes are scanned. The "unusually long" heuristic stays limited to free-text attributes so long URLs don't trip it (covered by a test). |
| B7 | Low | **Hidden-style gaps.** `color:transparent`, `height:0;overflow:hidden`, `max-height:0;overflow:hidden` and `transform:scale(0)` were not detected. | `hiddenFound = 0`. | Added. `font-size:0` already worked. |

Known limits that remain (document them in the README): white-on-white text, `filter:opacity(0)`, class-based hiding and anything set through external stylesheets cannot be detected, because the gateway never sees computed CSS.

### Apply it

```bash
cd <repo root>                       # the directory that contains gateway/
patch -p1 < stenix-engine-safety.patch
cp safety_regress_test.go gateway/
cd gateway && go vet ./... && go test -race ./...
go test -run xxx -fuzz=FuzzPruneHTML -fuzztime=60s ./...
```

The patch touches only `engine.go` and `safety.go` (about 196 changed lines) and applies cleanly to the uploaded files. I confirmed it with `patch --dry-run`.

---

## Part 3: Found by reading (please confirm)

### R1: Panic in `Optimize` crashes the whole process (High)

`Optimize` runs in a goroutine with no `recover()`. A panic there is not caught by `net/http`, so it takes down the gateway and breaks the fail-open promise.

```go
go func() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[stenix-proxy] recovered panic in Optimize: %v", r)
			ch <- result{err: fmt.Errorf("panic: %v", r)}
		}
	}()
	b, st, e := sp.engine.Optimize(ctx, rawBody)
	ch <- result{body: b, stats: st, err: e}
}()
```

The existing error path already forwards `rawBody`. Add a test that forces a panic.

### R2: Open relay when provider keys are set (High)

`PROXY_BIND_IP` defaults to `0.0.0.0`, the proxy has no authentication, and `applyAuthHeaders` injects your provider key whenever the client sends none. Anyone who can reach port 8080 can spend your API budget. Your `.env` contains no keys today, but the README tells users to set them.

Suggested minimum (not compiled):

```go
// proxy.go
func (sp *StenixProxy) authorized(r *http.Request) bool {
	want := os.Getenv("STENIX_GATEWAY_KEY")
	if want == "" {
		return true // dev mode
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Stenix-Key")), []byte(want)) == 1
}
// In ServeHTTP, after the /healthz and /readyz handling:
//   if !sp.authorized(r) { writeJSON(w, 401, map[string]any{"error": "unauthorized"}); return }
// In directRequest: req.Header.Del("X-Stenix-Key")   // never forward it upstream
```

Also change the default `PROXY_BIND_IP` to `127.0.0.1`, and at startup log a warning (or refuse to start) if a provider key is set, the bind is non-loopback and no gateway key exists. Provider SDKs can send `X-Stenix-Key` through their default-headers option.

### R3: Control API allows any web page to read local stats (Medium)

`handleStats` sets `Access-Control-Allow-Origin: *`. The port is bound to `127.0.0.1` in compose, but any page open in the browser can still read the stats (model names, paths, byte counts, costs). Restrict it to the UI origin:

```go
w.Header().Set("Access-Control-Allow-Origin", getEnv("STENIX_UI_ORIGIN", "http://localhost:3000"))
```

### R4: The savings number is an estimate, and it is overstated (High for your pitch)

`ComputeCostBreakdown` computes saved tokens as `promptTokens x (byte ratio)` and prices them at the **full input rate**. Two problems:

1. Byte ratio is not token ratio (HTML tags, JSON syntax and prose tokenize differently, and the payload includes tool schemas and other fixed parts).
2. Once prefix caching is working, most re-sent history is billed at the **cached** rate (often about 10% of input). Pricing saved tokens at the full rate can overstate pruning savings several times over.

This conflicts with the "verified savings" positioning. Before you quote any dollar figure:

- Label dashboard and report values **"estimated"** until validated.
- Price saved tokens with the observed cache mix: `saved$ ≈ savedTokens x (input x (1 - h) + cachedRead x h)`, where `h = cached_tokens / prompt_tokens` for that request.
- In shadow mode, get a real counterfactual by counting tokens on both payloads (a tokenizer, or the provider's token-count endpoint on a sample of requests).
- For the benchmark, report **provider-billed cost** from replaying the same traces in baseline and active modes, not the byte-ratio estimate.
- Anthropic cache writes are billed at a premium. `cache_creation_input_tokens` currently falls into the "uncached" bucket, so account for that.

### R5: Step-cache numbers can mislead (Medium)

The hash cache is process-wide with no session scoping. Replaying the same trace for baseline, shadow and active runs counts every replay as a "repeat". `repeatSavedUSD` is priced at the full input rate, so it is an upper bound. The cache also resets on restart.

- Scope keys by session (for example `X-Stenix-Session`, or a hash of the client's API key).
- Reset it (or restart) between benchmark runs.
- Label the figure "potential".

### R6: Pricing table is out of date (Medium)

The newest entries are `claude-opus-4`, `claude-sonnet-4`, `claude-haiku-4`, `gpt-4.1` and the o-series, and `gemini-2.5`. Newer model families (for example Claude 5.x) fall to the fallback rate, so billed and savings figures for them are wrong. Update from each provider's official pricing page (do not copy figures from memory or from blog posts), and add the cache-write rate.

### R7: Defaults conflict with the shadow-audit pitch (Medium)

- `STENIX_MODE=active` is the default in `.env`, `.env.example` and the Dockerfile. A shadow audit should start in `shadow`.
- `STENIX_FOLD=true` means the first `docker compose up` downloads a model of roughly a gigabyte before the gateway starts. Make folding opt-in (a compose profile), so the "set up in 30 minutes" claim is true.

### R8: Packaging and hygiene (Low to Medium)

- The zip contains `.env` and a 17 MB `stenix.exe`. Make sure neither is committed (check the **repo-root** `.gitignore`, not just `.dockerignore`). The `.env` I saw has no secrets, but the habit matters.
- Legacy env names (`SLIVER_*`, `STENO_*`) are still accepted. Fine for transition, but remove them before the public release and fix the README title ("Steno" vs "Stenix").
- The Dockerfile uses `golang:1.27-bookworm`. Confirm that tag exists on Docker Hub before release.

### R9: Result-cache memory bound (Low)

`resultCache` holds up to 1024 entries of up to 256 KB each, which is about 256 MB in the worst case. Bound it by total bytes instead of entry count.

---

## Part 4: MVP alignment

| MVP item (from earlier plan) | Status | Evidence | Next step |
| :-- | :-- | :-- | :-- |
| Visibility pass, `STENIX_SAFE=off/flag/sanitize`, counts only | **Done** (with Part 2 fixes) | `engine.go`, `safety.go`, tests | Apply the patch |
| Hidden inputs, `aria-hidden` off by default, untrusted label | **Done** | `isHiddenInput`, `DropAriaHidden`, `wrapUntrustedContent` | None |
| Step-cache hashing (measurement only) | **Done**, with caveats | `stepcache.go` | R5 |
| OpenAI and Anthropic focus | **OK** | All providers routed | Test only these two for the benchmark |
| Shadow audit report | **Partial** | Dashboard and `/api/stats` exist. No exportable report or ledger. Dollar figures are estimates. | R4, then add a JSON/CSV report export |
| Selector-safe HTML mode and reversible "fetch original" | **Missing** | `allowedAttrs` is fixed, so `class`, `data-testid` and similar are always stripped | Add configurable kept attributes (see below) |
| Canary mode gated on task success, plus task-success hook | **Missing** | No code for either | See design below. This is your main differentiator. |
| Top-3 cache-break detectors | **Missing** | Nothing found | Detect: changing timestamps or IDs in the system prompt, tool-order drift, mutated earlier messages |
| Pricing table update | **Not done** | R6 | Update from official pages |
| Authentication and safe defaults | **Not done** | R2, R3, R7 | Fix before any public release |
| Folding off by default | **Not done** | R7 | Compose profile |
| Tests | **Good**, 21 pass | Plus 7 new regression tests | Add a panic-recovery test and proxy tests on your machine |

### Canary mode: minimal design

The goal is to answer "does pruning change task success?" with data.

1. Client sends `X-Stenix-Task: <task id>` on every call of one task.
2. Gateway picks the arm **per task**, not per request: `arm = active if fnv32(taskID) % 100 < STENIX_CANARY_PCT else shadow`. Hashing keeps every step of a task in the same arm.
3. Record `arm` and a hashed task ID in the metrics row.
4. Add `POST /api/outcome` with `{task_id, success: true|false}`.
5. Dashboard compares success rate and cost per task by arm, with a confidence interval (for example Wilson), and shows "roll back" when the active arm's success is significantly lower.
6. Optional: auto-switch the gateway to shadow when the rollback condition is met.

Sketch inside `interceptRequest` (not compiled):

```go
active := !sp.shadowMode
if pct := getEnvInt("STENIX_CANARY_PCT", 0, 0); pct > 0 {
	if id := req.Header.Get("X-Stenix-Task"); id != "" {
		h := fnv.New32a(); h.Write([]byte(id))
		active = int(h.Sum32()%100) < pct
	}
}
// use `active` instead of `!sp.shadowMode` when choosing finalBody, and record the arm
```

### Selector-safe HTML: minimal design

- `STENIX_KEEP_ATTRS=data-testid,data-test,class` adds to `allowedAttrs` at startup.
- Better: learn attributes from the agent's own past actions (selectors it clicked) and keep only those.
- Reversible retrieval: store pruned-away originals only in memory with a short TTL, keyed by hash, and expose them through a tool or endpoint. This conflicts with "no prompt text on disk", so keep it opt-in and in memory only.

---

## Part 5: Suggested order

1. **Today:** apply the patch and regression tests. Run `go test -race ./...` and a 60 s fuzz on your toolchain.
2. **This week, safety and trust:** R1 (recover), R2 (gateway key, bind to loopback), R3 (CORS), R7 (shadow by default, folding opt-in).
3. **Benchmark credibility:** R4 (honest savings math), R5 (session scoping), R6 (pricing table). Then replay 50 to 100 browser tasks and report provider-billed cost.
4. **Differentiator:** canary mode and task-success hook, then selector-safe mode.
5. **Cache-break detectors**, then the exportable report.
6. **README:** list the known limits (Part 2) and what is and is not stored.

## What I could not verify

- The three proxy and control-plane tests and anything touching SQLite.
- Behavior under Go 1.27 and in the Docker build.
- Real-world false-positive rates for hidden-content dropping. Measure them on your own page corpus before recommending `sanitize`.
- Whether any of your tests fail only on Windows (the zip contains a `.exe`, so you may be developing on Windows).
