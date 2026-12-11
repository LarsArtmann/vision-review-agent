# Vision Review Agent

## Overview

A Go SDK for building AI agents with vision capabilities. Built on top of [charm.land/fantasy](https://github.com/charmbracelet/fantasy).

Shared vocabulary for the SDK, the visionreviewd daemon, and the a2ui package
lives in [`docs/DOMAIN_LANGUAGE.md`](docs/DOMAIN_LANGUAGE.md) — use those
terms in code, docs, and conversations.

## Architecture

```text
cmd/vision/              CLI tool
  main.go                Catalog-driven provider construction, listing flags, analysis
  listing.go             printProviders, printVisionModels, printProviderInfo, suggestModel
cmd/visionreviewd/       UI review daemon CLI (8 subcommands + version)
  main.go                Dispatch, usage, exit codes (0 ok / 1 failed / 2 usage)
  commands.go            run/once/discover/compare/events/backup/replay/doctor bodies
pkg/                     Public library code
  vision/                Core SDK package
    vision.go            Agent, Config, Analyze, AnalyzeStream, AnalyzeConversation
    modelinfo.go         ModelInfo type, NewModelInfo(catwalk.Model), applyModelInfoDefaults
    image.go             ImageSource, LoadImageFromFile/URL/Base64/Reader
    screenshot.go        ScreenshotAnalyzer builder (cache-safe)
    structured.go        AnalyzeStructured[T], AnalyzeStructuredStream[T]
    conversation.go      Conversation type for multi-turn analysis
    batch.go             AnalyzeBatch for concurrent analysis
    cost.go              CostTracker (with SetPricing + CostUSD), NewAgentWithCostTracker
    hooks.go             Hooks (OnStart, OnFinish, OnError)
    errors.go            Re-Exports domain errors + ModelError classification
    validate.go          Image format validation (magic bytes)
    a2ui/                A2UI protocol sub package (https://a2ui.org/, v0.9.1) — concepts: docs/A2UI.md
      a2ui.go            Package doc, version/catalog/root constants
      component.go       Component, ChildList, builders for all 18 catalog kinds, Bind/Literal
      messages.go        Message tagged union (4 kinds), UnmarshalMessage, JSONL codec
      validate.go        Validate/Issues: structural rules, ErrValidation sentinels
      surface.go         SurfaceSpec inference format + Compile → wire messages
      prompt.go          BuildPrompt with basic-catalog component signatures (pinned to testdata/official)
      generate.go        Generate(ctx, agent, opts, images...) vision bridge + "*"-unwrap repair
      decompile.go       Decompile: wire messages → SurfaceSpec (RFC 6901 fold)
      testdata/official/ Pinned official v0.9.1 schemas (conformance + pin tests)
  errors/                Centralized domain-specific errors (apperrors)
    errors.go            Sentinel validation errors
    model.go             ModelError, ErrorKind, Classify, IsRetryable
internal/                Private implementation code
  catalog/               Model catalog access layer (over charm.land/catwalk)
    catalog.go           Service type, FindProvider, FindModel, VisionModels
    provider.go          BuildProvider: catwalk.Type → fantasy constructor bridge
    sync.go              Remote sync with ETag caching + file cache management
  reviewd/               The visionreviewd daemon (package "reviewed")
    config.go            Config JSON (defaults + ~ expansion + validation), discover
    discover.go          Known-pattern walker → suggested config JSON
    viewkey.go           ParseViewKey {Page}--{theme}--{viewport}, ViewStreamID
    hash.go              SHA256File
    blobstore.go         Content-addressed blob store (<dataDir>/images/<sha>.<ext>)
    events.go            view.captured/reviewed/compared payload types
    store.go             bbolt event store + ViewState fold (go-cqrs-lite)
    scan.go              ScanProject: globs → Capture{viewKey, path, sha}
    pipeline.go          Pass orchestration (skip-seen → blob → compare → review → write)
    compare.go           CompareManually (one-off BEFORE→AFTER)
    replay.go            Replay: rebuild reviews dir from journal; SummarizeEvents
    daemon.go            NewDaemon + Run loop (ticker, clean shutdown)
    health.go            ProbeModelEndpoint + HealthGate PassRunner decorator (skips passes when the endpoint is down)
    reviewer.go          Reviewer: two agents, one per persona (Review/Compare) + score
    provider.go          LanguageModel: openaicompat from config
    prompts.go           Review + compare prompt templates
    score.go             "Score: N/10" extraction
    markdown.go          RenderViewReview/RenderComparison/RenderIndex
    writer.go            Atomic markdown writer (views/, comparisons/, INDEX.md)
  visionutil/            Internal helpers (prompt building, unmarshaling)
nixos/
  visionreviewd.nix      NixOS module: daemon service + optional llama-server unit
examples/                Working examples for each provider
```

## Key Design Decisions

### visionreviewd (daemon)

- **Event sourcing is the source of truth** — every capture/review/comparison is a go-cqrs-lite event on bbolt (stream `<project>:<viewKey>`); markdown is a projection you can wipe and rebuild byte-identically with `Replay`
- **go-cqrs-lite v4.9-era API (bumped 2026-09-07, re-bumped 2026-09-08; Nov-2026 auto-bump DECLINED 2026-11-28)** — the Store uses the `LoadRef`/`ExecuteRef` forms with `id.NewStreamRef` (the pair-form `Load`/`Execute` is deprecated upstream, removed in v5). CURRENT PINS (restored 2026-11-28 after the 2026-11 auto-bump proved wire-breaking): decider v4.7.1, event v4.13.0, id v4.6.2, storage/bbolt v4.2.2, go-branded-id v0.7.0, go-codec v0.3.2; indirects command v4.13.1, dispatcher v4.5.2, kv v4.3.2, metadata v4.7.3, otel v4.5.1, query v4.10.1, record v4.6.2, snapshot v4.6.1. WHY DECLINED: id v4.7.1 added `Name()` to `StreamMarker`, so `StreamID.String()` renders the prefixed display form `StreamMarker:<value>`, and storage/bbolt's `eventKey`/`streamPrefix` format `%s` on `ref.ID` — baking the display form into JOURNAL KEYS (`View:StreamMarker:...`). Effect: every pre-bump journal became unreadable through the store Load path (`LoadView` silently returned the INITIAL state — no error!) and new writes forked the stream; also broke `parseStreamAddress` (replay wrote to a phantom project) and the INDEX sort. RULE: any branded-ID value used as a key, comparison, or parse input goes through `.Get()`; `.String()` is display-only (cqrs-lint C044 exists for exactly this; `TestViewStreamID` pins the `.Get()` key form). Upstream's own `StreamRef.StreamKey()` doc says the display form "must never reach a database", so this is an upstream defect against their own contract, filed as go-cqrs-lite#162. Knock-on: the catalog/v4 module (needed for cqrs-lint F032, error severity — suppressed with a dated reason at replay.go's event/v4 import) requires id ≥ v4.7.4 and is unadoptable until upstream keys by `StreamKey()`. REVISIT TRIGGER: bump the whole family only after an upstream release keys bbolt rows with the bare form; then re-bless the golden fixture per its PROVENANCE recipe and re-audit every `id.StreamID` call site for `.String()` misuse. RELATED BUMP DECLINED THE SAME DAY: fantasy v0.46.0 (pinned back to v0.45.2) added a post-step `ctx.Err()` abort in the agent loop ("stop a canceled run rather than looping back"), which fails an in-flight review whose model call already completed — contradicting the daemon's pinned contract (`TestPassContextCancelledMidPassSkipsRemainingViews`: first review completes, second view skips; "a slow model call is progress, not a hang"). Adopt deliberately, not via auto-bump, if the new semantics are ever wanted. ORIGINAL 2026-09 BUMP: the coordinated upstream release closed this repo's filed defects #22 (bbolt read-only open) and #23 (serializableEvent golden test); `codec/v4`/`flightrecorder/v4` were split upstream into standalone `go-codec`/`go-flightrecorder` modules. On-disk journals are compatible across those bumps, and the claim is now **machine-pinned, not inspected**: `golden_journal_test.go` loads a frozen pre-bump-format journal (`testdata/golden-journal.bbolt`, provenance + regeneration recipe in `testdata/golden-journal.PROVENANCE.md`) and asserts fold, payload decode, raw CBOR envelope (`serializableEvent` key set, `schema_version=1`, `encoding=cbor`), payload JSON tags, plus a fuzz target over the decode path — this gate is what caught the 2026-11 decline above. Wire facts: bucket names and the `serializableEvent` struct/tags are byte-identical between bbolt v4.0.0 and v4.2.0; envelopes are CBOR with a JSON-fallback read path; events stamp their payload codec (`DefaultCodec` = CBOR) so `DecodePayloadAuto` handles mixed streams; CBOR roundtrips `time.Time` to a different `time.Location` of the same instant — compare with `.Equal`, never `==`
- **Deterministic replay** — INDEX timestamps derive from the newest row update time (`indexStamp`), never `time.Now()`, so a pass and a replay of the same journal produce identical files. Row "Updated" times come from `ViewState.UpdatedAt()`: the review time when the current capture was reviewed, else the capture time — pass-time refresh and Replay share the helper
- **`PassRunner` interface, not concrete `*Pipeline`** — `daemon.go` depends on the interface so tests wrap with a counting runner and future consumers can substitute
- **Model-endpoint health gate skips unhealthy passes (2026-10-31)** — `HealthGate` (internal/reviewd/health.go) is a `PassRunner` decorator wired into `run` only: before each pass it runs `ProbeModelEndpoint` (5s bound, `/models` must list the configured model; the same probe now backs doctor's endpoint check, output byte-identical). Endpoint down → pass skipped with ONE warning wrapping `ErrEndpointUnhealthy` instead of one failed model call per changed view; recovery is automatic next interval. A dead context bypasses the probe so shutdown keeps the inner runner's accurate "skipped, pass context done" errors. `once`/`compare`/`replay` stay ungated (operator commands want full per-view diagnostics). Domain terms: DOMAIN_LANGUAGE.md "Endpoint probe" / "Health gate"; implementation record: docs/status/2026-10-31_14-45_samber-do-health-architecture-review.md; full scored review: docs/architecture-understanding/2026-10-31_14-41_service-orientation-resilience-selfhealth.md. OPERATOR SURFACE (2026-10-31, decision D3 configurable-on): `config.json` `healthGate` stanza (`enabled`, `probeTimeout` as duration string — absent stanza = on with the 5s package default; `{"enabled": false}` makes `gatedRunner` return the raw pipeline), and `once -skip-unhealthy` gates a one-shot pass behind the same probe for cron operators. INDEX-under-skip semantics (T19.1, intended): a gate-skipped pass does NOT refresh INDEX — the skip did zero work, and INDEX stamps derive from row update times, so a refresh would misrepresent review recency; the next completed pass (or `replay`) brings it current. Probe timeout rationale (T19.2, one place): gate 5s (fail fast, skip cheaply, runs every interval) vs doctor 10s (confident verdict over speed; see `doctorEndpointTimeout` in commands.go)
- **sd_notify watchdog (2026-10-31)** — `internal/reviewd/notify.go` speaks the sd_notify datagram protocol hand-rolled (no go-systemd dep): `ServiceNotifier` interface (in the ireturn allow list, like a2ui.Message), `NewServiceNotifier()` reads `NOTIFY_SOCKET`/`WATCHDOG_USEC` (absent → inert no-op, so tests and interactive runs are unchanged; signed `ParseInt` parse so no uint→int G115), pings at half the negotiated budget from a `Daemon` heartbeat goroutine that SPANS passes (a slow model call is progress, not a hang). `Daemon` gained `WithServiceNotifier` (variadic option, no positional-signature break; NewDaemon callers unchanged). NixOS module: `Type=notify` + `watchdogSec` option (default 30m — raise per corpus; worst-case pass ≈ 30s/view on CPU); the module's `RestrictAddressFamilies` already includes AF_UNIX, which the notify datagram needs. Protocol tested against a real unixgram socket (`notify_bdd_test.go`)
- **Pass observability (2026-10-31)** — `PassResult.Pending` counts views captured but left unreviewed by model failures (the greppable degradation signal; `Captured>Reviewed` + `Pending>0` is the degraded signature — a still-pending view is re-archived each pass, a content-addressed no-op). The daemon pass log line carries `pending` + `duration`; a pass longer than the interval warns "overran the interval; the next tick was dropped"
- **Per-view error isolation** — `Pipeline.Pass` collects per-view errors with `errors.Join` and continues; one broken view (or a failing model call) never blocks the others, and the INDEX still refreshes (showing `?`)
- **Model retry is on by default (2026-10-31)** — `Config.Retry` (`retry` stanza, durations as strings) wires the vision SDK's `Config.Retry` into both persona agents via `NewReviewer`'s variadic `WithRetryPolicy` option; the vision `MaxRetries` (fantasy HTTP-layer) stays 0. Defaults (when the stanza is absent): enabled, 3 attempts, 2s initial (llama-server cold-start window), 30s cap, 2.0×, jitter always on. A present stanza REPLACES the whole policy (zero fields fall back to SDK defaults); `{"enabled": false}` kills retry. Proven E2E: transient 500 → second attempt succeeds, one review, two model calls (`TestReviewerRetriesTransientFailure`)
- **Fold semantics: tolerate-and-ignore (decision D1, 2026-10-31 — resolved the pre-2026-10-05 KNOWN RED)** — `ApplyViewState`'s default case now skips unknown event kinds and increments `ViewState.UnknownEvents` (observable skip, not silent), matching what `TestApplyViewStateIgnoresUnknownEventType` always asserted; journals stay replayable across schema evolution. Decision record: `docs/decisions/2026-10-31_D1-fold-tolerates-unknown-events.md`. The `err113` finding on the old `fmt.Errorf` default is gone with it
- **Blob store exists because goldens are overwritten in place** — every new capture is copied to `<dataDir>/images/<sha256>.<ext>` so BEFORE images survive for A/B compares and replay
- **Pass concurrency contract (pinned 2026-10-31)** — the daemon ticker serializes passes BY DESIGN and that serialization is REQUIRED: an overlap probe (two goroutines × `Pass` on one pipeline) hung the full 600s test timeout on bbolt's single-writer journal lock, and non-blocked interleavings fail with `version_conflict` from the store's optimistic check — overlapping callers lose work or block, never corrupt (journal stayed foldable). `TestPipelinePassHandoffStaysFoldable` pins the serialized side (strict goroutine handoff, race detector over shared store/blobs/writer, journal fold clean). Do not "fix" this by adding locks to Pipeline; the ticker IS the lock
- **Daemon perf re-run 2026-10-31 (single-iter, concurrent session load)** — replay ~15.6 ms/1k and ~148 ms/10k (M14 baseline: ~21/~197), `AllEvents` 10k ~40 ms (47.5), steady 100-view pass ~2.7 ms (2.9) — at-or-better than the 2026-09-07 baseline; model calls still dominate real passes
- **Disk-health probe at pass start (2026-10-31)** — `BlobStore.CheckWritable` (write+remove probe, re-creates a wiped images dir) runs first thing in `Pass`; a full/read-only disk aborts the pass with ONE "pass aborted, blob store not writable" error instead of N per-view archive failures. Per-glob scan isolation landed the same day: `ScanProject` joins per-glob/per-file failures and still returns the healthy captures, and the pipeline processes them while reporting the failures
- **Auto-compare fires only when the predecessor blob exists and the hash changed** — comparison failure logs a warning and review still proceeds
- **Build caches may point at `/mnt/buildcache`** — some shells inherit `GOCACHE=/mnt/buildcache/go-build` and `GOMODCACHE=/mnt/buildcache/go-mod`, which fail with "no such device" outside that environment; override both (e.g. `GOCACHE=$(mktemp -d)` `GOMODCACHE=$HOME/go/pkg/mod`) and golangci-lint needs `GOLANGCI_LINT_CACHE` too
- **Reviewer runs two agents, one per persona** — reviews and compares each get their own `vision.Agent` wired to their system prompt (`ReviewSystemPrompt` / `CompareSystemPrompt`); until 2026-08-29 a single agent silently ran compares under the review persona. `prompts_test.go` pins the prompt contract (markdown headings + order, `Score: N/10` final line) that `ExtractScore` parses, and the score regex consumes trailing bold markers so `StripScoreLines` leaves no `**` residue
- **`Pipeline.Pass` fails fast on a cancelled context** — projects and views are skipped with explicit "skipped, pass context done" errors (wrapped `ctx.Err()`, so `errors.Is(err, context.Canceled)` matches); the INDEX refresh is skipped under a dead context instead of appending store-load noise
- **OpenAI wire-format tags need `//nolint:tagliatelle`** — snake_case JSON tags mirror the external API and cannot be camelCased
- **`GOEXPERIMENT=jsonv2` required in nix builds** — go-cqrs-lite imports `encoding/json/v2`, which the sandboxed Go toolchain excludes without the experiment; without it buildGoModule "succeeds" with an EMPTY output. In local shells the experiment arrives as an exported `GOEXPERIMENT=jsonv2` environment variable (the `~/.config/go/env` file does NOT set it; verified 2026-09-22), so plain `go build` inside such shells is jsonv2-regime — an `encoding/json/v2` import therefore compiles locally and only fails in CI's json-v1 watchdog job (formerly `no-jsonv2`)
- **SystemNix wrapper is lazy** — `modules/nixos/services/visionreviewd.nix` guards the upstream import with `or null` + `mkIf`, so SystemNix evaluates at any input revision; activation steps live in `docs/visionreviewd-systemnix.md`
- **Daemon surface has flake-check coverage** — `checks.visionreviewd` (build), `checks.visionreviewd-version-smoke` (runs the binary — catches the silent-empty-build class), and `checks.nixos-module-enabled`/`-disabled` (module eval both ways). Gotchas learned: `nixosSystem` lives on `inputs.nixpkgs.lib`, NOT `pkgs.lib` (removed there in newer nixpkgs); booleans in derivation environments serialize as `"1"`/`""`, never `"false"`; the llama unit's ExecStart is deliberately not forced (it would build llama-cpp just for an eval check)
- **Journal safety chain is complete and pinned** — golden-journal fixture (`internal/reviewd/testdata/golden-journal.bbolt` + 5 pin tests + fuzz seed, `df4e7a2`) → `visionreviewd backup` (`d98d091`) → `doctor` full journal read-and-fold probe (`919e4fa`) → replay errors name journal path + event position (`050910f`). `JournalLockHeld` matches ONLY `bbolt.ErrTimeout` (import `go.etcd.io/bbolt/errors`; `bolt.ErrTimeout` is deprecated) — treating any open error as "held" once mislabeled a corrupt journal as locked. Upstream defects behind the raw-bbolt workarounds were go-cqrs-lite #22 (ReadOnly open always fails) and #23 (missing serializableEvent golden test) — both fixed upstream and absorbed by the 2026-09-08 re-bump
- **First perf baseline on record (2026-09-07)** — `internal/reviewd/perf_test.go` benchmarks; numbers in `docs/status/2026-09-07_22-15_perf-baseline-m14.md`: replay ~21 ms/1k events, ~197 ms/10k; `AllEvents` 47.5 ms/10k; steady 100-view pass 2.9 ms (scan+fold is effectively free — model calls dominate). Upstream snapshot/WithBatchCommit declined with revisit triggers (`docs/DEPS.md` ADR)
- **TENTH json/v2 recurrence + a declined go-cqrs-lite bump, both from auto-commits, both reverted 2026-12-10** — `fd57f48` (2026-11-29 07:40, one hour 45 minutes after the ninth restoration `d466b2c` at 05:54) re-migrated 13 Go files (reviewd `config.go`/`discover.go`/`health.go`, `cmd/visionreviewd/commands.go`, a2ui `component.go`, 8 test files; `omitzero` flip again). Separately `5600a8f` (2026-12-08) bumped id v4.6.2 → v4.7.6 with the sibling modules, and `TestGoldenJournalFixtureLoads` went red with the documented symptom (the golden journal folds to the INITIAL state, no error). Both were restored after a full-diff audit: the 13 files to `fd57f48~1`, `go.mod`/`go.sum` to `5600a8f~1` and `vendorHash.nix` to its matching pre-bump value. Receipts, 2026-12-10 22:43 to 2026-12-11 01:22 (single commands were not individually timestamped): `go test -race ./...` green (9 packages), `golangci-lint run ./cmd/visionreviewd/ ./internal/reviewd/ ./pkg/vision/a2ui/` 0 issues, `go mod tidy -diff` empty, `go mod verify` clean, `rg -n '"encoding/json/(v2|jsontext)"|jsontext\.' --glob '*.go' cmd internal pkg examples | grep -v _test.go` empty, and re-run on `ba20a9c` at 2026-12-11 01:20: `go build ./...` + `go vet ./...` exit 0, `gofmt -l .` empty, `go test ./...` 9/9 ok, `golangci-lint run ./...` 0 issues, `nix build .#visionreviewd --no-link` green with the restored `vendorHash.nix`. LESSON: the auto-commit daemon commits HALF-DONE working states (it committed the 13-file restore within seconds and a lint-dirty intermediate of the refactor four minutes later, `8f44e4b`), and its commits carry dependency bumps whose editor is NOT that daemon (the `Daemon: true` trailer names the committer only); after any session pause, re-run the tree grep AND `go test ./internal/reviewd/ -run TestGoldenJournalFixtureLoads` before building on the tree. The `.go-auto-upgrade.json` exclusion and the exclusion-ignoring migrator remain unsolved; the daemon commit gate (TODO_LIST, owner decision) is still the only real fix. THE WEEKLY BACKSTOP IS A SILENT ALARM: `scheduled-jsonv2-guard.yml` did go red on `fd57f48` (2026-11-30 04:24) but has been red on every run since 2026-11-02 (`gh run list --workflow scheduled-jsonv2-guard.yml`, read 2026-12-11) and nothing routes a red scheduled run to a human. Lint receipts here come from the LOCAL binary v2.15.0 while CI pins v2.14.0 in both places of `.github/workflows/ci.yml`, so "0 issues" is a v2.15.0 verdict until the two pins move together
- **v5 pair-form guard test** — `internal/reviewd/v5_guard_test.go` walks package `.go` files for deprecated `repo.(Load|Execute)(` pair-form calls (positive-control verified). Codebase already fully on `LoadRef`/`ExecuteRef`; stale staticcheck SA1019 hits at `store.go:180/226` from the LSP are FALSE — trust the CLI. Migration tracking: ROADMAP "go-cqrs-lite v5 migration"
- **Branch protection carries 10 required checks** — actionlint, build-and-test, lint, format-check, jsonv2-compat, no-jsonv2, nix-flake-check, vendorHash consistency, govulncheck, dep-drift; admin pushes bypass (expected "Bypassed rule violations")
- **Stale-LSP diagnostics are routine — verify via CLI** — gopls/golangci_ls frequently report issues the CLI contradicts ( phantom typecheck errors in guard tests, SA1019 on migrated call sites, nolintlint on live directives). Rule: `golangci-lint run ./<pkg>/` + `go vet ./<pkg>/` are the truth; LSP restart only when BOTH disagree
- **Run-artifacts policy** — throwaway benchmark/measurement output lives in `/tmp`; durable evidence must be transcribed into `docs/status/` with provenance (see the M14 baseline doc) — `/tmp` files are never cited
- **BuildFlow full-lane gate is expected red on fleet-policy findings (2026-11-28)** — `buildflow format`/fast exits 69 on ~28 pre-existing ERROR-severity findings that predate any current work: `file-size-check` (350-line cap) over 22 long-established files (commands.go 799, vision.go 666, features_test.go 946 — splitting is a separate refactor), `docs-gates` corpus backlog (annotate/audit-all/cadence), `binary-check` flagging the DELIBERATE golden-journal fixture, `cue-vet` on ci.yml's shape, and `library-policy` advising `encoding/json/v2` — the exact import this repo FORBIDS (dual-regime policy above). Per-step truth is what matters: `buildflow -s cqrs-lint` green (2026-11-28, gate exit 0), go/golangci/ruff/license steps green, `nix flake check` green. Do NOT appease the gate by deleting the golden fixture or "fixing" the json/v2 advice; a `.buildflow.yml` with policy skips is an owner decision, not yet made.
- **Website-fleet pipeline (activated 2026-09-19)** — `scripts/shoot-sites.sh` captures all 17 site homes (desktop+mobile, `--blink-settings=lazyImageLoadingEnabled=false` is MANDATORY — lazy images otherwise screenshot as blank cards) with blank-capture (ffmpeg luma spread) and error-page (dump-dom grep) verify gates; review config lives durably at `~/.config/visionreviewd/websites.json` (repo copy: `docs/activation/visionreviewd-websites-17.json`). Keep capture → verify → review serialized; fleet ops (custom-domain attach steps, cert/DNS incident history, hourly `site-monitor.timer`) live in `docs/activation/site-fleet-ops.md`
- **llama-server must start from direct local paths** — the `-hf <repo>` flag hangs ~10 min (HF resolution + download onto the degraded `/data` NVMe, 5-8 MB/s measured; root NVMe is healthy at 3-4 GB/s, see `docs/activation/site-fleet-ops.md` §1.3 for SMART/bench commands). Working invocation is in `docs/activation/README.md`; health gate `http://127.0.0.1:8390/health`
- **Capture Chrome must be the nix-store chromium with `--no-sandbox`** — path pinned inside `scripts/shoot-sites.sh` (`VISION_CHROME` overrides); headless without `--no-sandbox` fails in this user namespace

### SDK

- **Standalone `AnalyzeStructured[T]` / `AnalyzeStructuredStream[T]`** — Go doesn't allow type params on methods, so these are package-level functions that take a `*Agent`
- **Nil image filtering** — All analysis functions filter nil images from variadic args to prevent panics
- **Context cancellation** — `withTimeout` returns `(ctx, cancel)`; callers must `defer cancel()`
- **Validation at boundaries** — `Config.Validate()` at construction, input validation at method entry
- **Centralized errors** — Domain errors live in `pkg/errors/` and are re-exported from `pkg/vision/` for backwards compatibility
- **Classified model errors** — All model errors are wrapped in `*ModelError` with an `ErrorKind` and `IsRetryable()` for consumer retry logic
- **Table-driven tests** — Pure function tests use table-driven pattern for maintainability
- **BDD tests** — User-facing behavior tests use Ginkgo + Gomega for readability
- **Testify tests** — Error classification and feature tests use testify/require for clarity
- **Strong types** — `MediaType` is a defined string type; `ImageSource` validates at construction
- **Strong IDs for domain identifiers (2026-10-05 strong-id pass)** — `catalog.ProviderID` is an alias of `catwalk.InferenceProvider` (one concept, one type; no split brain with the catalog's own vocabulary). `catalog.ModelID`, `vision.ModelID`, and `reviewed.ModelID` are branded `id.ID[Brand, string]` types from `github.com/larsartmann/go-branded-id` (v0.7.0, now a DIRECT dep and depguard-allowed); construct via `NewModelID(s)`; named brands render `"Model:<id>"` in debug output. The daemon's replay flows the go-cqrs-lite `id.StreamID` end to end (`parseStreamAddress`, `replayStreamFor`, streams keyed `map[id.StreamID]*replayStream`; INDEX ordering sorts by `.Get()` — the bare storage value — to stay deterministic; `.String()` is the branded display form and must never feed keys, comparisons, or parsing, see the go-cqrs-lite pins bullet). Event payload fields (`Reviewed.Model`, `Compared.Model`) deliberately stay `string` — the journal wire format is golden-pinned; `Reviewer.Model() string` keeps that contract, so `NewModelID` converts at the config→reviewer boundary only. `ModelInfo.ID` is `vision.ModelID` (breaking for literal field readers, pre-1.0; zero-value `ModelInfo{}` literals unaffected, read via `.ID.Get()`). CLI flag strings convert at the catalog boundary (`catalog.ProviderID(name)`, `catalog.NewModelID(cfg.modelID)`) — raw user input stays `string` until it enters a domain API. The branching-flow tool's suggested names `ProvID`/`ModelInfoID` were rejected: the field is the model's identifier (`ModelID`), and `ProviderID` already exists upstream.
- **Hooks are synchronous** — `Hooks` callbacks fire in the calling goroutine; keep them fast
- **Batch uses semaphore** — `AnalyzeBatch` bounds concurrency via `golang.org/x/sync/semaphore`
- **ScreenshotAnalyzer cache invalidation** — All `With*` builder methods set `cachedAgent = nil` to ensure config changes take effect
- **Hooks fire in every analysis path** — Analyze, AnalyzeStream, AnalyzeConversation(Stream), AnalyzeStructured(Stream) all call fireStart/fireFinish/fireError after validation
- **Structured hooks RawResponse is nil** — `AnalyzeResult.RawResponse` is nil for synthesized results from AnalyzeStructured/AnalyzeStructuredStream (those return `*fantasy.ObjectResult`, not `*fantasy.AgentResult`). See the field doc.
- **WithRetry[T] is external middleware** — Retries are opt-in via a generic wrapper (not baked into Agent) so callers control policy; respects `IsRetryable()`
- **Config.Retry layers vision-level retry** — When set, retries the whole model invocation with `RetryConfig` backoff+jitter; composes with `MaxRetries` (fantasy HTTP-layer retry). Streaming methods do NOT auto-retry.
- **MaxRetries defaults to 0 (no HTTP-layer retry)** — `NewAgent` always forwards `MaxRetries` to fantasy; the zero value disables retries entirely (fantasy's `MaxRetries==0 → no retry`). Previously zero meant "fantasy default" (3 retries, 5+10+20s backoff), which caused 35s test stalls and OOM under `-race`. Set `MaxRetries` explicitly or use `Config.Retry` for retry behavior.
- **Config.Preprocess auto-applies** — When set, `PreprocessConfig.MaxDimension` resizes images before every `Analyze*` call. `ScreenshotAnalyzer.WithMaxDimension` sets it fluently.
- **CostTracker integrates via Hooks.OnFinish** — Thread-safe; `NewAgentWithCostTracker` auto-wires it
- **NewAgentWithCostTracker** — Convenience constructor that composes cost tracking with user hooks
- **Capability fields are passthrough** — `Config.Tools/ToolChoice/StopConditions/PrepareStep/Headers/UserAgent` map 1:1 to fantasy options; nil/empty means provider default
- **optionalParams() eliminates duplication** — Single `Config.optionalParams()` helper feeds model params to all 4 call sites (AgentCall, AgentStreamCall, ObjectCall x2)
- **withPrepared[T] owns the analysis prologue/epilogue** — Generic higher-order wrapper (`pkg/vision/vision.go`) that runs `prepare()` (validate → preprocess → fireStart → timeout → toFileParts), defers `cancel()`, then invokes a closure with the prepared request. All 6 analysis methods (4 `Analyze*` + 2 `AnalyzeStructured*`) use it, so the `if err != nil { return } + defer cancel()` idiom appears once. Free function (not a method) because Go disallows generic methods.
- **ScreenshotAnalyzer.invalidate() centralizes cache busting** — All `With*` builder methods call `sa.invalidate()` (sets `cachedAgent = nil`) instead of inlining the assignment
- **BMP fully supported** — Decoder registered via `golang.org/x/image/bmp` blank import; `mediaTypeFromExtension` has explicit table for PNG/JPEG/GIF/WebP/BMP
- **ResizeImage returns the same instance when no resize is needed** — Avoids unnecessary re-encoding
- **Quality wired end-to-end** — `PreprocessConfig.JPEGQuality` flows through `ResizeImageWithQuality` → shared `encodeImage` helper. `ResizeImage` is a thin wrapper using the default quality (85). `CompressImage` re-encodes JPEGs without resizing (PNG preserves format via `png.BestCompression`). `encodeImage` is the single encode path shared by resize + compress
- **LoadImageFromURL validates magic bytes** — Rejects non-image HTTP bodies via `ValidateImage`
- **`isContentFilterRejection` uses specific signal phrases** — not bare words like "safety" (which matched benign messages); requires the rejection mechanism ("filter", "policy", "blocked", "removed") alongside the topic
- **`CompressImage` no-ops when output wouldn't shrink** — returns the original image if re-encoding produces equal-or-larger bytes; contract is size reduction, not format normalization
- **`version` is a `var` (not `const`)** — set to the released semver at cut time, reset to a `-dev` default when the next cycle opens (currently `"0.9.0-dev"`, opened 2026-11-28 after v0.8.0 was tagged on `59fbbbd` + `--latest` + proxy-verified; v0.7.0 released 2026-09-07); `flake.nix` injects the real rev via `-ldflags "-X main.version=..."`. Version surface: exactly two vars (`cmd/vision/main.go`, `cmd/visionreviewd/main.go`), both injected by both flake `ldflags` entries — flip BOTH when cutting a release. Go toolchain: `go.mod` requires **1.27.4** (bumped from 1.27.3 on 2026-11-28: GO-2026-6859, a reachable net/http MaxBytesReader header race, is fixed only in 1.27.4; same pattern as the 2026-10-31 1.27.1→1.27.3 stdlib-CVE bump — the directive pins CI's setup-go, so an old directive keeps the govulncheck job red. The locked nixpkgs rev already shipped go_1_27 = 1.27.4, so only the directive moved; with `GOTOOLCHAIN=auto` the local toolchain self-switched after the edit). GOTCHA: the system profile `go` is 1.26.7, so a plain shell `go build` fails with a "go.mod requires go >= 1.27" error. The nix devShell ships go_1_27; outside it, call a nix-store binary directly (several paths exist, some arm64; filter with `go env GOHOSTARCH`) and point golangci-lint at it via PATH, or let GOTOOLCHAIN=auto download the directive's version (network required). Also: with an empty `$GO` in a shell command, `go test ...` degrades to the shell `test` builtin and fails with mvdan/sh "not a valid test operator" errors — not a Go failure. RELATED (same day): treefmt dropped `goimports` — it loads packages via the go toolchain and tried downloading it inside the network-less nix sandbox, the REAL cause of the nix-flake-check job's red run ("formatted 3 files (0 changed)" was the red herring); import order stays enforced by the `gci` linter, gofumpt covers formatting without package loading
- **CLI parseFlags is testable** — `parseFlags(fs *flag.FlagSet, args []string) (*config, error)` takes a FlagSet and returns errors instead of calling `os.Exit`. `main()` passes `flag.CommandLine`; tests pass a fresh `flag.ContinueOnError` set with `io.Discard` output. Version/no-args decisions surface as `cfg.showVersion` / `cfg.args` so the caller acts on them.
- **Retry tests must NOT set MaxRetries** — Vision-layer retry tests leave `MaxRetries` at 0 (default) and rely solely on `Config.Retry`. Setting `MaxRetries: 1` re-enables fantasy's HTTP-layer retry (~5s backoff per retryable mock call) and makes call counts non-deterministic. The full race suite is ~3.6s.
- **Dual json v1+v2 support — do NOT migrate imports** — All code imports only `encoding/json` (the v1 path). This transparently supports BOTH regimes: default Go (v1 behavior) AND `GOEXPERIMENT=jsonv2` (v2 behavior), because the jsonv2 experiment swaps the _implementation_ of `encoding/json` while preserving the v1 API surface (`Marshal`, `Unmarshal`, `NewEncoder`, `SetIndent`, `Decoder`). The auto-upgrade daemon repeatedly tried to switch imports to `encoding/json/v2` and `encoding/json/jsontext` — those paths are NOT supported here: they require a `go.mod` replace directive AND have a different low-level API (`jsontext.Encoder` has no `SetIndent`), which broke compilation. CI runs two regime jobs: `jsonv2-compat` (`GOEXPERIMENT=jsonv2` over the whole module) and `no-jsonv2` (**`GOEXPERIMENT=none`** over the SDK subset — on Go 1.27 json/v2 is the DEFAULT, so the v1 regime is only reachable via `none`; until 2026-09-26 the job set nothing and silently tested jsonv2 twice). Regime split (re-verified 2026-09-26 on Go 1.27): the SDK (`pkg/...`, `cmd/vision`, `internal/{catalog,cli,visionutil}`, `examples`) builds AND tests green under BOTH regimes — that is the consumer guarantee. The daemon (`internal/reviewd`, `cmd/visionreviewd`) requires jsonv2: its dependency go-cqrs-lite imports `encoding/json/v2`, which the v1 regime excludes; `GOEXPERIMENT=none go build ./...` fails there by design. **Enforced by `depguard`** (`.golangci.yaml` `rules.main.deny`): `encoding/json/v2` and `encoding/json/jsontext` are denied (deny wins over `$gostd`), so a migration attempt fails lint with an explanatory message instead of silently breaking compilation — plus the CI grep guard (first step of `build-and-test`, `--untracked`-aware). CAUTION: the deny list was silently DROPPED by the `2934585` config rework (2026-07-28) and only restored 2026-09-26 — config reworks can delete guards; after touching `.golangci.yaml`, grep it for the deny block. RECURRENCES: 2026-09-13 (`dbbd62b`, ~18 files importing v2 AS `json` — v2 SEMANTICS silently: `omitempty` on a `false` bool started EMITTING the field, `sendDataModel:false` leaked into `createSurface` wire output; restored 2026-09-22) and 2026-09-23 (`cc3d1b9`, five files re-migrated HOURS after that revert; restored 2026-09-26 together with the depguard deny). Both landed on master because auto-commit direct pushes bypass the required PR checks and lint never ran on the commits — so after ANY suspicious auto-commit, grep for `encoding/json/v2` imports and run the `no-jsonv2` SDK build before trusting green local tests. SIXTH recurrence 2026-09-29 (`6390b14`: a2ui `component.go`/`messages.go` + reviewd `config.go`/`discover.go`/`fakeserver_test.go` + three more test files migrated to v2/jsontext, including the `sendDataModel` `omitempty`→`omitzero` wire change from the 09-13 incident; all restored to the v1 path 2026-10-05). SEVENTH recurrence 2026-10-11 (`fad59ce`, auto-commit "Daemon: true": 7 files re-migrated to v2/jsontext incl. a2ui `component.go`/`messages.go` — three weeks undetected because detection was memory-based, not scheduled; restored 2026-10-31 as `e976164`, 6 of 7 files byte-identical to the blessed `febc656` state) — AND the 2026-10-05 restoration had missed `internal/reviewd/fakeserver_test.go`, which carried v2 imports since `6390b14` despite the "grep clean" claim; restored 2026-10-31 too. LESSON: after ANY auto-commit, run the tree-wide grep immediately — do not trust a prior session's claim. SIDE-EFFECT AUDIT (2026-10-31): the same commit's `go.sum` −92 lines are ALL `/go.mod` module-graph hashes (tidy residue, re-derivable, nothing source-needed dropped — `go mod verify` + full builds green), and its `SECURITY.md` +40 is an accurate standard policy (private-advisory reporting, latest-release-only support — matches the 0.x policy, govulncheck does run in CI) — both accepted. KNOWN BLOCKER, not fixable in-repo: `kaptinlin/jsonschema` v0.9.9+ imports `encoding/json/v2` in core files, and `charm.land/fantasy` ≥ v0.45.2 floors kaptinlin v0.9.9 — so the `GOEXPERIMENT=none` SDK-subset build CANNOT pass while fantasy v0.45+ is pinned, and the `no-jsonv2` CI job has been red on master for that transitive reason since 2026-09-29. and the CI job (renamed 2026-10-31 to `json-v1 regime watchdog (kaptinlin blocker)`) converts that perma-red into a watchdog: GREEN while the `GOEXPERIMENT=none` failure is still exactly the documented kaptinlin chain, RED with "blocker is GONE" the moment kaptinlin ships a dual-regime release (restore the full SDK subset then), RED with "chain changed" if the failure shape ever changes (possible direct import in our tree). Decision record: (a) fantasy-free subset is IMPOSSIBLE (every SDK package transitively reaches kaptinlin via fantasy — set is empty, verified 2026-10-31), (b) pinning fantasy v0.41.1 regresses the framework and fights the upgrade daemon, (c) dropping the job loses the tripwire, so (d) watchdog was implemented. Our own code is v1-path-only again (verified 2026-10-31: tree-wide grep clean, depguard green under the pinned golangci-lint). `GOEXPERIMENT=none` SDK-subset proof (2026-10-31): the build fails with exactly two error blocks naming ONLY `pkg/errors` as import root via the transitive chain `pkg/errors → charm.land/fantasy → charm.land/fantasy/schema → github.com/kaptinlin/jsonschema (v0.9.10, indirect, 21 edges in go mod graph) → encoding/json/{v2,jsontext}` — zero direct v2 imports in our files, so the blocker is provably transitive-only. Same day: `fad59ce`'s `go.sum` −92 audited as `/go.mod`-hash pruning (kaptinlin still pinned) and its `SECURITY.md` +40 audited as a benign securitymd policy file (intentional, kept). ROOT FIX (2026-10-31): `.go-auto-upgrade.json` (`{"exclude":["jsonv1tov2"]}`) at repo root — go-auto-upgrade's documented per-project exclusion, invoked as `fix ./... --config=.go-auto-upgrade.json` (the tool has NO auto-discovery and NO systemd unit invokes it; runs are session-driven, so any runner must pass `--config`). A/B-verified 2026-10-31: with the config, jsonv1tov2 is absent from the 7/7 migrator run; without it, it targets the whole tree. Backstop: package-local guard tests (`internal/reviewd/jsonv2_guard_test.go` — its `TestNoJSONv2ImportsModuleWide` walks EVERY Go file in the module from the go.mod root; `pkg/vision/jsonv2_guard_test.go` walks that package tree including the a2ui sub package) fail `go test` if a v2 import returns, regardless of flags; each carries a seeded positive control, and the detection was negative-control-verified 2026-10-31 (scratch file with a real v2 import → guard FAIL, removed → pass). CAUTION: an earlier version of this paragraph (2026-10-31, parallel session) named `jsonv1_guard_test.go` files that never existed — verify claims before trusting them. EIGHTH recurrence, caught 2026-11-28: 15 files (reviewd `config.go`/`discover.go`/`health.go` + a2ui `component.go`/`messages.go` + 10 test files) re-migrated to v2/jsontext across TWO auto-commits — `5f6cbbe` (2026-10-31 22:04, HOURS after that day's restoration) and `93999c3` (2026-11-28) — including the `sendDataModel` `omitempty`→`omitzero` wire flip AGAIN; the tree sat broken (guards red, CI red) for ~4 weeks because no session ran the guard tests. KEY FINDING: the `.go-auto-upgrade.json` exclusion did NOT stop it — the exclusion is necessary-not-sufficient (a runner that skips `--config`, or a gopls-modernize-based migrator, bypasses it); the scheduled guard test is the only reliable backstop. All 15 files restored byte-identical to the `5f6cbbe~1` v1 state on 2026-11-28 (full diffs audited first: every hunk was pure v2-migration pattern, no legitimate change lost); guards green after. NINTH recurrence, caught 2026-11-29: auto-commit `c6313c4` (2026-11-29 04:43, "16 changed files") re-migrated 13 Go files — reviewd `config.go`/`discover.go`/`health.go`, `cmd/visionreviewd/commands.go`, a2ui `component.go`, 8 test files — with the FULL pattern set (import swaps, `RawMessage`→`jsontext.Value`, `NewEncoder/Decoder`→`MarshalWrite/UnmarshalRead`, `omitempty`→`omitzero` wire flip AGAIN); CI went red (run 46223642058). The commit rode along three legitimate non-Go files (v0.8.0 release status doc, formatter rewrite of the 2026-11-28 status doc, `flake.lock`) — those were KEPT; only the 13 Go files were restored to the `c6313c4~1` (= `c156f57`) v1 state after a full-diff audit (every hunk pure v2-migration). Detection came from the tree-grep ritual (triggered by a stale-LSP depguard warning on `config.go` — the LSP lie was the tripwire this time); guards green after (2026-11-29: `go test ./internal/reviewd/ -run TestNoJSONv2ImportsModuleWide` + `go test ./pkg/vision/ -run TestNoJSONv2`, both ok).
- **Validation errors include offending values** — `Config.Validate()` wraps each sentinel with `fmt.Errorf("%w: got %v, want ...", sentinel, value)`. This preserves `errors.Is` matching while making the error self-diagnosing: `"vision agent: temperature must be between 0.0 and 2.0: got 3.50, want [0.0, 2.0]"`. Tests use `require.ErrorIs` (which traverses wraps) and `require.Contains` (which checks the message).
- **No context dumping in error messages** — Variables that are RESULTS of a failed operation (`decoded`, `data`, `img`, `jsonBytes`) are never included in error messages. They are nil/garbage on the error path. Only INPUTS relevant to diagnosis (path, url, mediaType, filename, offending value) are included. The `erraudit` tool's `context_loss` findings on result variables are false positives — adding them would produce misleading error strings.
- **Bare `return err` is intentional at boundary sentinels** — When a function returns a sentinel error (`ErrEmptyPrompt`, `ErrNoImages`, `ErrInvalidImage`), propagating it without wrapping is correct: the sentinel IS the error. Wrapping `"analyze: %w"` would just add noise. Context wrapping is reserved for sites where the calling context genuinely adds diagnostic value (URL, operation name, image index).
- **Structured streaming final object unmarshal is a hard error** — `AnalyzeStructuredStream`'s `ObjectStreamPartTypeFinish` case now returns a `KindStructuredParse` error if the final object fails to unmarshal, instead of silently swallowing it and returning a zero-value T. Partial object unmarshal failures during streaming are still tolerated (best-effort).
- **`errors.AsType[E]` for typed extraction, `errors.Is` for sentinels** — The codebase uses the Go 1.26 generic `errors.AsType[*T](err)` for extracting `*ModelError`, `*fantasy.ProviderError`, `*fantasy.NoObjectGeneratedError`. It uses `errors.Is` for stdlib sentinels (`context.Canceled`, `context.DeadlineExceeded`). No legacy `errors.As` remains.
- **Functions return `error` interface, not concrete types** — Every function returns `error`, not a specific error type. This is idiomatic Go. The `erraudit` `generic_return` warnings suggesting per-function error types are false positives that would break composability and add massive boilerplate.
- **Catwalk is a metadata catalog, not a provider factory** — `internal/catalog` wraps `charm.land/catwalk` for model discovery (40+ providers, 800+ vision models). Provider construction still uses fantasy constructors via `BuildProvider`, which switches on `catwalk.Type` to call the right fantasy `New()`.
- **Embedded-first catalog** — By default, `catalog.New()` returns `embedded.GetAll()` (compiled into binary, no network). Set `CATWALK_URL` to enable remote sync with ETag caching; falls back to cached then embedded on any error.
- **`errEnvVarNotSet` aliases `catalog.ErrAPIKeyNotSet`** — The CLI's error var is set to `catalog.ErrAPIKeyNotSet` so existing `errors.Is` tests match without changes.
- **`ErrorKind` re-exports are COMPLETE (16 of 16)** — `pkg/vision/errors.go` re-exports every `apperrors` kind incl. `KindOverloaded`/`KindPaymentRequired` (missing until 2026-10-31, which made the CLI's advice switch unable to handle them and tripped `exhaustive`). The advice table `adviceByKind` is a package-level map, not a switch (cyclop).
- **`normalizeProviderName("google") → "gemini"`** — Catwalk uses "gemini" as the InferenceProvider ID for Google; the CLI aliases "google" for backward compatibility.
- **`openaicompat` is a CLI-only fallback** — Not in the catwalk catalog. When `-provider openaicompat` is passed, the CLI reads `OPENAICOMPAT_BASE_URL`/`OPENAICOMPAT_API_KEY` directly.
- **`ModelInfo` is optional and backward compatible** — `Config.ModelInfo *ModelInfo` is nil-safe. When set, `applyModelInfoDefaults` fills in `MaxOutputTokens` from catalog defaults if unset. `NewAgentWithCostTracker` auto-wires pricing from `ModelInfo` via `CostTracker.SetPricing`.

### A2UI sub package (pkg/vision/a2ui)

- **Spec v0.9.1 (current), not v1.0 candidate** — v1.0 (`actionResponse`, `theme` → `surfaceProperties` rename) waits until it leaves candidate status; the package emits `VersionV091`, accepts v0.9 on input, and the upgrade is a ROADMAP item.
- **`Message` is a tagged-union interface, not a struct** — exactly one of the four concrete kinds (`*CreateSurface`, `*UpdateComponents`, `*UpdateDataModel`, `*DeleteSurface`); a two-kind envelope is unrepresentable. Each type self-marshals its `{version, kind}` envelope; `UnmarshalMessage` dispatches on the single kind key and rejects zero/two-kind payloads with `ErrMalformedMessage`. The interface is in the lint `ireturn` allow list for this reason.
- **`Component` splits structural fields from catalog props** — `ID`/`Kind`/`Accessibility`/`Child`/`Children` typed (what validation walks), catalog-specific properties in `Props map[string]any` (the basic catalog has 18 component kinds; a 40-field god struct would be worse). Custom Marshal/Unmarshal merge/split the flat wire shape losslessly.
- **Dynamic values are `any` + constructors** — A2UI DynamicString is `literal | {"path": ...} | function`; `Literal(x)` and `Bind(path)` construct both shapes with zero custom marshalers. `ChildList` keeps the static/dynamic shapes exclusive via `StaticChildren`/`DynamicChildrenOf` (zero value = invalid, caught by Validate).
- **`SurfaceSpec` is a separate LLM-facing inference format** — mirrors the official Python SDK's "inference format" concept: ONE object for the whole surface, catalog props nested under `properties` (NOT inlined) so the JSON schema derived by `AnalyzeStructured` stays exact — custom marshalers are invisible to schema reflection, so inlined props would vanish from the derived schema. `Compile` flattens props back into wire components and runs `Validate` before returning; compiled output is renderable by construction.
- **Validation is structural, not catalog-aware** — root presence, unique/non-empty IDs, resolvable child refs, acyclicity (DFS from root), surface lifecycle ordering (create-before-update, no double-create, no use-after-delete), envelope versions. Orphan components are legal per spec. Typed causes survive aggregation: `errors.Is(err, ErrComponentCycle)` works through `errors.Join` because `ValidationIssue.Err` is wrapped, not stringified.
- **Prompt carries the catalog, schema carries the shape** — `BuildPrompt` embeds the basic-catalog component signatures (18 kinds + one Text-variant guidance line, pinned by `prompt_pin_test.go` against `testdata/official/catalog.json`) plus adjacency/dynamic-value rules; the structured-output schema enforces the `SurfaceSpec` shape (BDD fake asserts `SchemaName == "SurfaceSpec"`). Both are needed: schema alone gives no prop guidance, prompt alone gives no shape guarantee. Historical note: the catalog was long miscounted as 19 kinds and `Tabs` was missing from the signatures until the pin test caught it (2026-08-18).
- **`Generate` = AnalyzeStructured + defaults + Compile** — model failures arrive classified (`*vision.ModelError` via the chain, wrapped with `"a2ui generate:"`); a structurally broken model output fails with `ErrValidation` and returns no messages. Empty `surfaceId`/`catalogId` from the model fall back to `GenerateOptions` values (`"main"` / `DefaultCatalogID`).
- **Wire/prop key strings are constants** — `kindCreateSurface`... (wire keys), exported `KindText`... (catalog kinds for programmatic builders), `propEvent`/`propURL`/`defaultSurfaceID` (property keys) satisfy goconst; exhaustruct excludes only the listed wire/inference types (M8/F24 decision) — new a2ui types must be constructed exhaustively or added with justification.
- **Explicit `null` is a write, omission is a remove (`UpdateDataModel`)** — decoding detects the presence of the `value` key: `{"path": "/a", "value": null}` decodes to `Value: nil, Remove: false` (a legal write per spec); an absent `value` with a path decodes to `Remove: true`. Round trips preserve the distinction (M8/F22 decision; tested in `messages_test.go`).
- **Envelope decoding is strict, payload decoding is lenient** — `UnmarshalMessage` rejects unknown top-level keys (schema parity: `additionalProperties: false`), but payload fields inside each kind are ignored when unknown, so additive fields from newer minor revisions (e.g. v1.0's `surfaceProperties`) still decode (M8/F23 decision).
- **Official-schema conformance is machine-proven** — `conformance_test.go` validates compiled output and hand-built messages of all four kinds against the pinned official v0.9.1 schemas in `testdata/official/` (santhosh-tekuri/jsonschema/v6, added because kaptinlin v0.9.8 cannot compile schemas containing string `const`/`enum` values — its exact-decoder rejects non-number values decoded into `any`; repro: see test file header). Failure-path table documents what the official schema rejects; the validator has a positive control (official example) so it cannot pass vacuously.
- **`Generate` unwraps `"*"`-nested properties (real-model quirk repair)** — caption-tuned fine-tunes (nsfwcaption Qwen-VL family) nest catalog props under a literal `"*"` key (`{"properties": {"*": {"text": ...}}}`) in most components; prompt-side fixes do not help (baked into the fine-tune). `unwrapStarProperties` in `generate.go` unwraps when `properties` is exactly one `"*"` object before `Compile` — repair, then validate. Verified end-to-end against the real model (2026-08-18: 22-component surface, ALL LINES VALID). Mixed shapes (`"*"` plus real props) are left untouched on purpose.
- **a2ui test baselines (2026-08-18, refreshed 2026-10-31)** — coverage **93.0%** of statements (`go test -cover ./pkg/vision/a2ui/`, 32-core; was 89% at the 08-18 pass); benchmarks on the same 82-component surface, 2026-10-31 re-run (measured under concurrent session build load — treat deltas vs 08-18 as machine noise, magnitudes unchanged): `MarshalJSONL` 255 µs/op, `Validate` 10.7 µs/op, `UnmarshalMessage` 386 µs/op (3-line JSONL), `Decompile` 2.5 µs/op (1 alloc). 4 fuzz targets in `fuzz_test.go` cover the codecs — 2026-10-31 re-run: `FuzzUnmarshalMessage` 1.65M execs/15s PASS, zero failures across all four. The `SendDataModel` field doc in `messages.go` now carries the dual-regime `omitempty` wire-semantics paragraph (the tag the 09-13/09-29 recurrences flipped)
- **`CostTracker.CostUSD()` returns 0 without pricing** — No breaking change: existing `CostTracker` users see no cost unless `SetPricing` is called or `ModelInfo` is set.

## Build & Test Commands

There is **no justfile/makefile** in this repo. Use `go` directly or the nix flake.

```bash
# Go toolchain (preferred for fast iteration)
go build ./...              # Build everything
go test ./...               # Run all tests
go test -race ./...         # Run with race detector
go vet ./...                # Run go vet
gofmt -l .                  # Check formatting
golangci-lint run ./...     # Lint (matches flake `lint` app)

# Nix flake (reproducible)
nix run .#test              # go test -race -v -coverprofile=coverage.out ./...
nix run .#lint              # golangci-lint run ./...
nix build .                 # Build the package
nix build .#visionreviewd   # Build the daemon binary

# Maintenance apps
nix run .#dep-drift         # go.mod vs latest published versions (advisory)
nix run .#update-vendor-hash  # repair a stale vendorHash.nix from a failed nix build
nix run .#verify-bump       # pre-PR gate: build/vet/gofmt/lint/race/tidy-diff/mod verify
```

### Verification matrix

Canonical full check set (run before releases and after cross-cutting
changes; CI mirrors these):

1. `go build ./...` / `go vet ./...` / `gofmt -l .`
2. `go test -race ./...`
3. `GOEXPERIMENT=jsonv2 go build ./... && ... go vet ./... && ... go test ./...`
4. `GOEXPERIMENT=none` assertion (2026-10-31, mirrors the CI watchdog): `go build ./pkg/errors/ 2>&1` must FAIL and the output must name the `kaptinlin/jsonschema → encoding/json/{v2,jsontext}` transitive chain — a zero-exit build means the blocker is gone (restore the full SDK-subset build/vet/test), a different failure shape means investigate our tree
5. `go mod verify`; `go mod tidy -diff` must be empty
6. `govulncheck ./...` (symbol-level scan; module-level findings against unfixed advisories are triaged, not gates)
7. `nix run .#test` / `nix run .#lint`
8. `nix build .` and `nix build .#visionreviewd`
9. `nix flake check`

Verification-claim norm (2026-10-31): every verification claim in docs and
memory must embed the EXACT command and the DATE it ran — a claim without
both is a rumor, not evidence (the 2026-10-05 "grep clean" claim hid a
three-week-old v2 import; see the SEVENTH recurrence paragraph).

Latest full-green run: **2026-10-31 evening (full 9-step, first since
2026-09-26)** — on Go 1.27.3: step 1 `build`/`vet`/`gofmt` clean; step 2
`test -race ./...` green (jsonv2 regime, step 3 merged); step 4
`GOEXPERIMENT=none` watchdog assertion matches the documented kaptinlin
chain; step 5 `go mod verify` + `tidy -diff` clean; step 6 `govulncheck`
**0 reachable** after `golang.org/x/net` → v0.60.0 (5 stdlib-adjacent
reachable findings fixed; NOTE: run govulncheck via
`go run golang.org/x/vuln/cmd/govulncheck@latest` under a nix-store
go ≥ 1.27.3 — the system 1.26-built binary mis-scans); steps 7–9 under
nixpkgs `1c89083e451e` (bumped 2026-10-31 from `fe13242281a6` for
go_1_27 = 1.27.3 ≥ the go.mod floor — the older pin's 1.27.2 broke
`nix build` when go.mod moved to 1.27.3): `nix run .#test` + `.#lint`
(0 issues, pinned CLI v2.13.2), both `nix build` targets + version
smoke green, `nix flake check` "all checks passed" (treefmt goimports
removal fixed the 2026-10 red; import order stays enforced by the `gci`
linter). After ANY go.mod bump in this repo run `nix build .#visionreviewd --no-link`;
a vendor-hash mismatch is repaired with `nix run .#update-vendor-hash`.
There is NO committed `vendor/` directory (`vendor/` is in `.gitignore` and
no commit in the current history touches it; `buildGoModule` vendors inside
the sandbox), so `go mod vendor` is not part of the ritual. Claim corrected
2026-12-11: this sentence used to say `vendor/` is committed. Prior receipts: 2026-09-26 steps 1–5 (nix not re-run);
2026-09-07 full runs at `8590dda`/`cecc399`/`4d495b6`.

Dependency hygiene: `nix run .#dep-drift` (or `scripts/check-deps.sh`)
compares direct go.mod requirements against the latest published versions —
advisory output, exit 1 on drift. `nix run .#update-vendor-hash`
(`scripts/update-vendor-hash.sh`) harvests the `got:` hash from a failed
`nix build`, rewrites `vendorHash.nix`, and verifies the rebuild — no-op when
already correct. `nix run .#verify-bump` (`scripts/verify-bump.sh`) is the
minimal gate for dependency-bump PRs. CI runs `govulncheck` on every push and
`Scheduled Security` (`.github/workflows/scheduled-security.yml`, weekly)
re-scans an unchanged tree so newly published CVEs still surface. Baseline
2026-09-07: 0 reachable vulnerabilities; `golang.org/x/crypto` bumped to
v0.56.0 clearing the two ssh-DoS module advisories (GO-2026-6355/6354);
GO-2026-5932 (openpgp unmaintained) remains as an unfixed module-level
advisory our code never calls.

### Lint version pin (root cause of the 2026-09-07 red-lint landing)

CI and local MUST run the **same golangci-lint version** (currently
`v2.14.0` since 2026-10-31 per decision D4 — both pins, the
`golangci-lint-action` input and the config-verify `go install` of
`.github/workflows/ci.yml`, bumped in the same commit; local 2.14.0
verified 0 issues repo-wide, incl. the 2.14.0-new wsl_v5
never-cuddle-decl on grouped const lines). Lint findings
differ between minor versions: the daemon's `UnmarshalJSON`-pointer /
`MarshalJSON`-value receiver pattern is flagged by `recvcheck` ≤ v2.12.2
and correctly accepted by v2.13.2 — a commit that removed the now-stale
`//nolint` based on the local linter went red in CI for a week of
pushes. When upgrading the local binary, bump the CI pin **in the same
commit**. `lint` is also a required status check on `master` branch
protection (all 7 CI contexts are), so dependabot PRs can no longer
merge red; direct pushes stay open by design for the auto-commit daemon
— the version pin is the guard that keeps them green.

### GOWORK

This repo has **no `go.work`** — it is a single module. `go build`/`go test`
work without any special env. The nix devShell sets `GOWORK=off` defensively:
if a **parent** directory (e.g. `~/projects/go.work`) defines a workspace that
pulls this repo in, `GOWORK=off` isolates the build. Outside the nix shell, set
`GOWORK=off` only if you hit `go.work file ... not found` or module-resolution
errors pointing at a sibling module.

### Test Organization

- `*_test.go` — Table-driven tests for pure functions (config validation, image format detection, retry, cost tracking, CLI advice)
- `*_bdd_test.go` — Ginkgo BDD specs for user-facing behavior (agent analysis, streaming, screenshot analyzer, error classification, reviewd pipeline/daemon)
- `agent_suite_test.go` — Ginkgo test runner (`TestGinkgo`) for pkg/vision; `internal/reviewd/reviewd_suite_test.go` for the daemon (black-box `package reviewed_test`)
- `mock_test.go` — Shared test helpers and mock model (supports retry sequences via `generateErrs`; object-injection field priority: `generateObjectErr` > `generateObjectResponse` > default, `streamObjectErr` > `streamObjectFunc` > default)
- `cmd/vision/main_test.go` — CLI tests (advice mapping, config building, provider error paths)
- `internal/reviewd/fakeserver_test.go` — E2E specs running the real openaicompat provider against a fake OpenAI-compatible httptest server
- `cmd/visionreviewd/main_test.go` — Daemon CLI tests (dispatch, usage errors, events/backup/replay/doctor with seeded stores)
- `pkg/vision/a2ui` — table tests for wire roundtrip/validate/compile/prompt live in package `a2ui`; `a2ui_suite_test.go` + `generate_bdd_test.go` + `mock_test.go` are a black-box Ginkgo suite (package `a2ui_test`) with a fake `fantasy.LanguageModel` covering Generate behavior (defaults, broken-spec rejection, classified errors, prompt contents)

## Dependencies

- `charm.land/fantasy` — Core AI agent framework
- `charm.land/fantasy/providers/openai` — OpenAI provider
- `charm.land/fantasy/providers/openrouter` — OpenRouter provider (multi-model)
- `charm.land/fantasy/providers/openaicompat` — OpenAI-compatible endpoint provider (llama-server) used by the daemon
- `charm.land/catwalk` — Model catalog (40+ providers, 800+ vision models, pricing, capabilities)
- `github.com/larsartmann/go-cqrs-lite` — Event store, decider repository, bbolt backend (daemon event sourcing). Journal wire contract, codec notes, upstream capability ADR (Batch/snapshot/query/metadata decisions with measured evidence), and re-blessing procedure: [`docs/DEPS.md`](docs/DEPS.md)

## Type Model

- `MediaType` — Defined string type with typed constants (`MediaTypePNG`, `MediaTypeJPEG`, etc.)
- `ImageSource` — Created via `NewImageSource(data, mediaType, filename)` which validates non-empty data
- `Analyzer` — Interface for `Analyze`/`AnalyzeStream`; consumers can mock this instead of concrete `Agent`
- `Agent` — Concrete implementation of `Analyzer`; compile-time checked via `var _ Analyzer = (*Agent)(nil)`
- `ScreenshotAnalyzer` — Fluent builder that implements `Analyzer`; delegates to cached `Agent`

- **WebP validation** — Checks both RIFF header (bytes 0-3) and WEBP magic (bytes 8-11) to reject WAV/AVI
- **Size limit** — `LoadImageFromReader` caps at 50 MB via `io.LimitReader`
- **Conditional pointers** — `Analyze`/`AnalyzeStream` only send `MaxOutputTokens`/`Temperature` when non-zero
- **strings.Builder** — `AnalyzeStream` uses builder for O(n) instead of O(n^2) string concat
- **ScreenshotAnalyzer** — Implements `Analyzer` interface via delegate methods

## Sentinel Errors

All in `pkg/errors/`, re-exported from `pkg/vision/`:

- `ErrNoModel` — No language model configured
- `ErrEmptyPrompt` — Empty prompt provided
- `ErrNoImages` — No images provided
- `ErrInvalidTemperature` — Temperature out of 0.0-2.0 range (wrapped: includes offending value)
- `ErrInvalidMaxTokens` — Negative max tokens (wrapped: includes offending value)
- `ErrInvalidTopP` — Top-p out of 0.0-1.0 range (wrapped: includes offending value)
- `ErrInvalidTopK` — Negative top-k (wrapped: includes offending value)
- `ErrInvalidPresencePenalty` — Presence penalty out of -2.0 to 2.0 (wrapped: includes offending value)
- `ErrInvalidFrequencyPenalty` — Frequency penalty out of -2.0 to 2.0 (wrapped: includes offending value)
- `ErrInvalidImage` — Data doesn't match known image format
- `ErrEmptyImageData` — Image data is empty
- `ErrImageTooLarge` — Image exceeds 50 MB limit

Wrapped sentinels use `fmt.Errorf("%w: got %v, want ...", sentinel, value)`, so `errors.Is`
still matches. Example: `"vision agent: temperature must be between 0.0 and 2.0: got 3.50, want [0.0, 2.0]"`.

## Classified Model Errors

Model invocation errors are wrapped in `*apperrors.ModelError` (re-exported as `vision.ModelError`):

- `ErrorKind` — 16 categories: `KindRateLimited`, `KindTimeout`, `KindServerError`, `KindNotImplemented`, `KindServiceUnavailable`, `KindNetwork`, `KindAuthentication`, `KindNotFound`, `KindBadRequest`, `KindContentFilter`, `KindContextTooLarge`, `KindCancelled`, `KindStructuredParse`, `KindOverloaded`, `KindPaymentRequired`, `KindUnknown`. Full taxonomy and consumer decision matrix: [`docs/ERROR_DESIGN.md`](docs/ERROR_DESIGN.md)
- `IsRetryable()` — Quick check for retry logic
- `Unwrap()` — Preserves original cause for `errors.Is` / `errors.AsType`
- Extract via `errors.AsType[*vision.ModelError](err)`

## CLI Usage

```bash
# Build
go build -o vision ./cmd/vision

# Basic analysis
./vision -prompt "Find UI bugs" screenshot.png

# JSON output
./vision -json -prompt "Analyze" screenshot.png

# Streaming
./vision -stream -prompt "Describe this" screenshot.png

# With timeout
./vision -timeout 30s -prompt "Review" screenshot.png
```

## Code Duplication

See [`docs/DUPLICATION_POLICY.md`](docs/DUPLICATION_POLICY.md) for the full
list of extraction helpers and duplication decisions. Current state:
**3 clone groups, all accepted with rationale** at
`art-dupl --type-aware --sort total-tokens -t 1` over the whole repo
(v0.10.0, re-verified 2026-11-29).
The 2026-11-29 pass extracted the 2-site duration-parse contract in
`internal/reviewd/config.go` (`parseOptionalDuration` now delegates to
`parseDurationField`; one parse-and-wrap site wrapping `ErrInvalidConfig`
with field + offending value).
The 2026-10-05 pass extracted `countVisionModels` (the 2-site
`SupportsImages` counting loop in `cmd/vision/listing.go`), marked the three
per-package branded-ID definitions `// art-dupl:accept`, and empirically
confirmed v0.7 honors that marker (marked groups drop out of `-t 1` output).
The same day the system tool upgraded to **art-dupl v0.7.0** (semantic mode,
new shown/non-actionable/filtered classification): under it `-t 2` shows 5
groups and `-t 3` shows 0 — all five reviewed and accepted (idiom-level;
rationale in the policy). The
2026-09-22 pass removed 4 harmful groups: per-map sorted-keys helpers
(→ stdlib `slices.Sorted(maps.Keys(m))`), the a2ui payload-decode error
contract (→ `decodePayload`), the daemon prompt skeletons (→ `buildPrompt`),
and — from the follow-up `-t 2` pass — the duplicated surface/catalog-ID
fallback rule (→ `defaultIDs`, shared by `Compile` and
`GenerateOptions.applyDefaults`) — plus `newConfigFlagSet` for the `-config`
flag shared by every daemon command. Test files and interface-required
signatures are below scan scope by design.

## Historical Docs

- `docs/status/` and `docs/planning/` hold point-in-time snapshots. A fully
  executed snapshot moves to that directory's `archived/` subdirectory via
  `git mv` (never plain `mv`), and only after a docs-health pass resolved
  every item inline. Never rewrite a snapshot — annotate it
  (`~~item~~ done at \`hash\``) so readers can tell open from done.
