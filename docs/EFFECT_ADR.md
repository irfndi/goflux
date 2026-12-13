# ADR: Evaluate Effect for the Telemetry Worker

- **Status:** Accepted (reject adoption now; revisit on the triggers below)
- **Date:** 2026-12-13
- **Scope:** `telemetry/worker/` only. The Go core library is unaffected (see
  [Go-side equivalents](#go-side-equivalents)).
- **Decision in one line:** Do not adopt Effect or `@effect/schema` in the
  telemetry worker. Keep the plain `fetch` handler and close its small gaps
  with idiomatic stdlib TypeScript instead.

## Context

The only TypeScript in this repository is the telemetry worker:
`telemetry/worker/src/index.ts` is a single 315-line, 9.6 KiB file with zero
runtime dependencies (`package.json` lists only devDependencies: wrangler,
typescript, workers-types). It exposes four routes (`POST /v1/telemetry`,
`GET /v1/health`, `GET /v1/stats/{summary,errors,usage}`), validates payloads
with a hand-written `isValidPayload` (lines 259–307), and runs D1 prepared
statements. Workers Observability is already enabled in `wrangler.toml`.

The question: would [Effect](https://effect.website) (typed errors, Schema
validation, structured logging/tracing, dependency injection via Layers)
genuinely improve this code enough to justify its cost?

### What Effect would buy here — and what it maps to in this worker

| Effect feature | Worker reality today |
| --- | --- |
| Typed error channel (`Effect<A, E>`) | One conflated handler: the `try/catch` at lines 210–226 returns `400 "invalid json"` even when `storeEvent` fails (a D1 error is misreported as a client error). The stats routes have no catch at all. Real, but small: a typed `HttpError` + one top-level catch fixes it in ~20 lines. |
| Schema validation | `isValidPayload` already enforces every constraint (integer `v ≥ 1`, length caps, enum `type`, bounded `context` map). Its only weakness is opacity: it returns `boolean`, so the API replies a generic `400`. The Go client discards responses entirely (`post()` ignores body and status), so richer schema errors have no consumer today. |
| Retry / scheduling / streams | Nothing to retry, stream, or schedule. Stateless POST → one INSERT; stats are read-only SELECTs. |
| Dependency injection (Layer/Context) | Exactly one binding (`DB`) and one secret, read straight from `env`. No services to compose. |
| Structured logging / tracing | Observability is already on (`head_sampling_rate = 1.0`). Effect's `CloudflareTracer` is part of the experimental `@effect/platform-cloudflare` and, per its README, needs `workerd 1.20261113.1+` and `nodejs_compat` or a `compatibility_date` of 2026-08-04+; this worker pins `2026-01-01`. For three sequential handlers, structured `console.*` into Workers Logs covers the need. |
| Concurrency | The one latency wart — `getSummary` awaits six independent D1 queries sequentially — is fixed by `Promise.all`, not by a fiber runtime. |

In short: every Effect selling point targets complexity this worker does not
have (long-running programs, service graphs, queues, retries, multiple
consumers of a shared schema). The two genuine gaps (error conflation,
duplicated auth check at lines 198–204 and 230–236) are plain-refactor sized.

### Cost, measured

Method: local bundles with `esbuild --bundle --minify --format=esm`
(what Wrangler uses), gzip at level 9, on this machine, 2026-12-13.
Standalone snippets mimic the real payload struct; figures are the
*increment* Effect adds, before the worker's own code.

| Bundle | Raw | Gzip |
| --- | --- | --- |
| **Current worker (whole thing)** | **5.2 KiB** | **1.6 KiB** |
| Effect v4 core only, subpath import (`effect/Effect`) | 28.8 KiB | 10.3 KiB |
| Effect v4 Schema only, subpath import (`effect/Schema`) | 75.9 KiB | 25.8 KiB |
| Effect v4 Effect + Schema, payload-shaped (subpath) | 79.6 KiB | 26.9 KiB |
| Effect v4 Schema via barrel import (`from "effect"`) | 314.0 KiB | 101.7 KiB |
| Effect v3 `@effect/schema@0.75.5` Schema decode | 171.1 KiB | 53.6 KiB |

Observations from measuring:

- Even the best case (subpath imports, schema-only value) grows the worker
  bundle roughly **15× raw / 16× gzip** versus the entire current worker.
  A full `HttpRouter` adoption is larger still — Effect's own PR measurement
  puts a minimal `HttpRouter` worker at ~283 KiB raw / 41 KiB gzip
  ([effect#7927](https://github.com/Effect-TS/effect/pull/7927)).
- Import style is a footgun: the barrel import (`import { Schema } from "effect"`)
  measured **4× larger** than the subpath import under esbuild. Upstream's
  headline numbers (minimal program ~7.1 kB min+gzip; Effect+Stream+Schema
  ~20 kB in v4 vs ~70 kB in v3, per the
  [v4 beta post](https://effect.website/blog/releases/effect/40-beta)) come
  from their own bundling setup and do not reproduce under esbuild here —
  plan from local `wrangler deploy --dry-run` numbers, not marketing figures.
- Bundle size is *not* a platform-limit problem: since 2026-09-04 Cloudflare
  accepts up to 64 MiB uncompressed on all plans (the old 3 MiB free /
  10 MiB paid *compressed* limits were removed —
  [changelog](https://developers.cloudflare.com/changelog/post/2026-09-04-increased-worker-size-limit/),
  [limits](https://developers.cloudflare.com/workers/platform/limits)).
  The cost is the conflict with the byte-reduction goal for this worker, plus
  parse/startup time on a larger bundle. 15× growth against a sibling effort
  whose explicit aim is shrinking this exact bundle needs a benefit of the
  same order. There isn't one.
- Version constraints (npm, 2026-12-13): `effect@4.2.1` is `latest`;
  `@effect/schema@0.75.5` is frozen on the v3 line with peer
  `effect@^3.9.2` — v3 Schema and v4 core cannot be mixed (verified: npm
  `ERESOLVE` when co-installing). "Schema only" therefore means either the
  maintenance-only v3 line (feature-frozen per Effect's v4 post) or v4's
  Schema, which the v4 migration guide still lists among the *unstable*
  modules whose APIs may break in minor releases. V4 also requires
  TypeScript ≥ 5.9; this worker pins `typescript@^5.7.3`. And
  `@effect/platform-cloudflare@4.2.1` is explicitly experimental and peer-
  depends on `@alchemy.run/cloudflare` — a second framework adopted to use
  the first.

## Decision

**Reject Effect (and schema-only partial adoption) for the telemetry worker
at this time.** The worker is 315 sequential lines with no retries, streams,
service graph, or schema consumer beyond the handler itself; async/await is
the idiomatic tool and is already correct here. Effect's runtime, learning
curve, and version churn buy nothing measurable against a ~15× bundle
increase that directly contradicts the byte-reduction goal.

### Recommended stdlib alternative (for the worker-refactor slice)

1. **One typed error path.** Throw/return a small discriminated `HttpError`
   (status + message); a single catch in `fetch` maps it to a response.
   Separate JSON-parse failures (400) from D1 failures (500, logged) —
   fixing the current conflation in the telemetry `catch`.
2. **Dedupe auth.** Extract `requireAuth(request, env)` for the two
   duplicated bearer-token checks.
3. **Parallelize reads.** `Promise.all` the six independent queries in
   `getSummary`.
4. **Validation with receipts (optional, ~free).** Have `isValidPayload`
   return the first failing field instead of `boolean`, so 400s can name it.
   Keep the hand-rolled checks; the constraint list is the schema.
5. **Observability stays native.** Structured `console.log`/`console.error`
   JSON → Workers Logs (already enabled); no logger framework.

### If adoption is ever chosen: phased plan

1. Bump `typescript` to ≥ 5.9 and `compatibility_date`; measure the baseline
   with `wrangler deploy --dry-run` before touching code.
2. Schema-only first, subpath imports only (`effect/Schema`), behind the
   existing handler. Gate: bundle growth accepted in writing, parity tests
   against `isValidPayload` behavior (including length caps and the
   `context` record rules).
3. Only then consider Effect core at the edges (`Effect.tryPromise` around
   D1, `runPromise` in `fetch`). Skip `@effect/platform-cloudflare` and
   `HttpRouter` until they are stable — the manual stdlib router is 4 routes.

## Revisit triggers

Re-open this ADR when any of these becomes true:

- The TS surface grows beyond this worker (a second package/Worker that
  could share a schema or runtime).
- Payload schema goes to v2 with nested structures or cross-field rules that
  make hand validation the riskiest code in the file.
- The worker gains queues, workflows, streaming, or retry/backoff needs.
- OpenTelemetry tracing becomes a stated requirement.
- Effect v4 Schema graduates from `unstable` and
  `@effect/platform-cloudflare` drops its experimental status — and a fresh
  local bundle measurement shows the combined cost has fallen materially.

## Go-side equivalents

Effect is TypeScript-only; the Go core needs no analogue migration. For the
record, and correcting a common assumption: the Go library does **not**
currently propagate `context.Context` (zero occurrences in `pkg/`) — it is
synchronous in-process computation, and the telemetry reporter is a
fire-and-forget goroutine (`pkg/telemetry/telemetry.go`) with an
`http.Client{Timeout: 10s}` whose errors are deliberately swallowed so
telemetry can never break user code. Error *wrapping* is present where it
matters: `fmt.Errorf("...: %w", err)` throughout `pkg/series/loader.go`.
Go's stdlib idioms (`error` returns, `%w` wrapping, goroutine + `sync`
primitives) already cover the concerns Effect addresses in TS; if context
propagation is ever wanted for cancellation, that is a standalone Go-side
decision, unrelated to this ADR.

## References

- Worker source: `telemetry/worker/src/index.ts` (315 lines, zero runtime deps)
- Effect v4 announcement (bundle claims, v3 maintenance-only, "v3 remains
  recommended for production" at beta time):
  <https://effect.website/blog/releases/effect/40-beta>
- Effect v4 migration guide (unstable modules incl. Schema; 7.1 kB minimal
  claim): <https://github.com/Effect-TS/effect/blob/main/MIGRATION.md>
- Minimal `HttpRouter` worker bundle (283 KiB raw / 41 KiB gzip):
  <https://github.com/Effect-TS/effect/pull/7927>
- `@effect/platform-cloudflare` README (experimental; `CloudflareTracer`
  workerd/compat-date requirements):
  <https://github.com/effect-ts/effect/blob/main/packages/platform/cloudflare/README.md>
- Cloudflare Workers size limits (64 MiB uncompressed, all plans):
  <https://developers.cloudflare.com/workers/platform/limits> and
  <https://developers.cloudflare.com/changelog/post/2026-09-04-increased-worker-size-limit/>
- npm registry, 2026-12-13: `effect@4.2.1` (latest), `@effect/schema@0.75.5`
  (peer `effect@^3.9.2`), `@effect/platform-cloudflare@4.2.1`
  (experimental; peer `@alchemy.run/cloudflare`)
- Local bundle measurements: esbuild `--bundle --minify --format=esm`,
  gzip-9, 2026-12-13 (table above; v4 = effect@4.2.1, v3 = effect@3.22.6 +
  @effect/schema@0.75.5)
