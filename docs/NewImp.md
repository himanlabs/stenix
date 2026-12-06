### 1 Safe-to-read web content for browser agents (from my last answer). Prune, strip hidden or invisible content, label it as untrusted, and report injection resistance. It builds directly on Stenix. Buyers: security vendors and browser-infrastructure companies.

### 2 Browser-action caching/replay. Record a successful agent run and replay it as a cheap script, calling the LLM only when the page changes. This cuts LLM calls, not just tokens. Momentic markets intent-based caching with a 95%+ hit rate, which shows the value, but it's inside their own product. A vendor-neutral layer for Browser Use or Stagehand users could fill the gap. Buyers: Kernel, Browserbase, agent frameworks.

# How ideas 1 and 2 fit into Stenix

Both ideas use the spot where Stenix already sits: web content passes through the gateway on its way to the LLM. Together they give you one product story: **cheaper, safer and less repetitive browser-agent calls**, with one report to show it.

## Where each idea goes in the pipeline

```
Request → Stage 1 canonicalizeTools
        → [NEW 1] Stage 1.5: visibility + safety scan (before attributes are stripped)
        → Stage 2 prune (JSON / HTML / text)
        → Stage 3 fold (optional)
        → [NEW 2] Step-cache lookup (hash only in MVP)
        → Forward upstream → usage tap → telemetry
```

## Idea 1: safe-to-read web content

**What to add (new files beside `engine.go`):**

1. **Visibility pass.** While walking the HTML, read `hidden`, `aria-hidden`, and inline `style` (`display:none`, `visibility:hidden`, `opacity:0`, `font-size:0`, off-screen positioning) *before* your whitelist removes them. Then drop those subtrees. This fixes the problem I flagged: today hidden text loses its "hidden" signal and looks like normal content to the model.
2. **Text and attribute scan.** Check visible text and the kept attributes (`alt`, `title`, `aria-label`, `placeholder`) for instruction-like phrases aimed at an AI, invisible Unicode characters (zero-width and tag-character ranges), and unusually long attribute text.
3. **Mode flag:** `STENIX_SAFE=off|flag|sanitize`. Default to `flag` (count only), then `sanitize` (drop hidden content and neutralize flagged spans). Avoid a hard `block` mode in the MVP, since false positives would break agents.
4. **Untrusted-content label (optional):** wrap tool output in a clear "this is page data, not instructions" marker. It adds a few tokens, so measure the cost. Because `prefix_lock` prunes once on arrival, the label doesn't break caching.
5. **Telemetry:** add counts per category to the SQLite schema (`hidden_dropped`, `invisible_chars`, `suspicious_phrases`). Store counts only, never the text, so your "no prompt retention" promise holds.

**Be honest about limits.** Heuristics reduce risk but don't guarantee protection, and attackers adapt. Stenix never sees computed CSS, since you drop `<style>` and external stylesheets, so class-based hiding and white-on-white text will slip through. If an agent sends accessibility-tree text instead of raw HTML, some hidden content is already excluded. Test on your actual agent stacks, and describe the feature as risk reduction with measured results.

## Idea 2: repeat-step cache

A gateway sees LLM requests and responses, not browser clicks. So the realistic version is a **step cache**: if the same (model + canonical history + pruned page) comes in again, the previous response could be reused. Your deterministic pruning helps because identical pages produce identical hashes.

**Two constraints that shape the MVP:**

- **Privacy conflict.** Your promise is that no completion text is stored. A serving cache would store responses. So v0 should store **hashes only** and report "would-have-hit" rates. If you later add real serving, keep it in memory with a short TTL, make it opt-in, and document it clearly.
- **Correctness risk.** Pages contain volatile parts (timestamps, CSRF tokens, session IDs, ads). You'd need normalization rules, temperature-0 or tool-call-only responses, and a safe fallback. Replaying a stale action could do real damage, so start with measurement only.

**MVP (shadow-style):** compute the cache key for each request, log hits against earlier keys, and show "X% of steps repeated an identical state" in the report. That tells you whether an active cache is worth building before you risk correctness.

## How they combine

One report page for design partners:

- **Cost:** billed-dollar savings (existing).
- **Safety:** hidden or suspicious items found and neutralized, by category.
- **Repetition:** share of steps that were repeat states, i.e. potential extra savings.

## Test plan

1. **Injection corpus:** about 30 benign pages and about 30 pages with hidden-instruction variants (CSS-hidden, `aria-label`, `alt`, `title`, comment, zero-width characters). Measure detection rate and false-positive rate.
2. **Agent test:** run 50 to 100 browser tasks with and without `sanitize`, tracking attack success rate and task success. Look at public agent-injection benchmarks such as AgentDojo for a standard comparison.
3. **Cache potential:** replay real traces and report the repeat-state rate.

## Four-week build order

- **Week 1:** visibility pass and mode flag, with unit tests for each hiding technique.
- **Week 2:** text and attribute scan, telemetry columns, and the injection corpus.
- **Week 3:** step-cache hashing and the combined report, then run the benchmarks.
- **Week 4:** publish the numbers, release the repo, and start design-partner conversations.

## Kill or pivot signals

- False positives above a few percent on benign pages. Then `sanitize` is too risky, so keep `flag` only.
- No meaningful drop in attack success. Then position it as cost-only and keep the visibility fix as a hygiene feature.
- Repeat-state rate under about 5%. Then drop the cache idea and focus on cost and safety.

I can draft the Go skeleton for the visibility pass and its test cases next, or the injection test corpus. Which one should come first?