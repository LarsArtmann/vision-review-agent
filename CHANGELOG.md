# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

### Added

- **Fleet monitoring (shipped 2026-09-19/20, recorded late)** —
  `scripts/site-monitor.sh` escalates a KNOWN-broken target with a critical
  notification once it has been known for 7+ days (re-alerting daily), and
  `scripts/review-fleet.sh` appends a per-site score-trend digest after each
  cycle. `scripts/family-redeploy.sh` (rebuild + redeploy loop for the
  template-family sites) is committed under `scripts/`.
- **`defaultIDs` table test** — `pkg/vision/a2ui/defaultids_test.go` pins the
  surface/catalog ID fallback rule at its unit (both empty / one empty /
  neither), no longer only through the Compile and Generate suites.

### Changed

- **`openConfiguredPipeline` returns a struct** — the daemon CLI helper that
  opens the config, pipeline, and store now returns a small
  `configuredPipeline` value plus an exit code instead of five positional
  returns.
- **Tenth json/v2 recurrence reverted (2026-12-10)** — auto-commit `fd57f48`
  (2026-11-29 07:40, one hour 45 minutes after the ninth restoration `d466b2c` at 05:54) re-migrated 13
  Go files to `encoding/json/v2` / `jsontext`, including the
  `omitzero` flip on the daemon's retry config. All 13 were restored to
  their pre-migration state after a full-diff audit; tree grep, guards, and
  lint are green again.
- **go-cqrs-lite family bump declined (2026-12-10)** — auto-commit `5600a8f`
  (2026-12-08) moved id v4.6.2 to v4.7.6 and the sibling modules with it,
  which makes the pinned golden journal load as an empty stream
  (`TestGoldenJournalFixtureLoads` red). Pinned back to the recorded v4-era
  set and `vendorHash.nix` to its matching value.

### Fixed

- Nothing yet.

## [0.8.0] - 2026-11-28

### Added

- **sd_notify watchdog** — `run` announces `READY=1` at startup and pings
  `WATCHDOG=1` from a background heartbeat at half the negotiated
  `WATCHDOG_USEC` budget (spans whole passes: a slow model call is progress,
  not a hang). The NixOS module switches the unit to `Type=notify` with a
  configurable `watchdogSec` (default 30m, documented against the
  worst-case pass). Outside systemd the notifier is an inert no-op
  (`internal/reviewd/notify.go`, protocol-tested against a real unixgram
  socket).
- **Health-gate operator surface** — `config.json` gains a `healthGate`
  stanza (`{"enabled": false, "probeTimeout": "8s"}`) per decision D3:
  on by default, configurable for cron operators and odd endpoints.
  `visionreviewd once -skip-unhealthy` gates a one-shot pass behind the same
  probe the daemon loop uses.
- **Pass observability** — every pass log line carries `pending` (views
  captured but left unreviewed by model failures — the greppable degradation
  signal) and `duration`; a pass that overruns the interval logs
  "overran the interval; the next tick was dropped".
- **doctor blob-dir probe** — doctor now also probes
  `<dataDir>/images` writability, so a broken blob store fails health
  checks before the first capture.
- **Health gate on the daemon `run` loop** — `HealthGate` (a `PassRunner`
  decorator) probes the configured model endpoint before each pass; while
  the endpoint is down, passes are skipped with a warning instead of burning
  doomed model calls, and the next healthy pass picks the views up
  unchanged. `visionreviewd doctor` delegates to the same shared probe
  (`ProbeModelEndpoint`), and `cmd/vision` maps all 16 `vision.ErrorKind`
  values to operator advice.
- **json/v2 recurrence root-kill** — `.go-auto-upgrade.json`
  (`{"exclude":["jsonv1tov2"]}`) committed at the repo root (the migrator's
  documented per-project exclusion; A/B-verified: with the config the
  migrator skips this repo, without it rewrites the whole tree), plus guard
  tests in `internal/reviewd` and `pkg/vision` (sub package a2ui included
  via the walk) that fail `go test` the moment a
  `encoding/json/v2`/`jsontext` import returns — positive-control-proven and
  CI-bypass-immune. `internal/reviewd` additionally walks the whole module,
  so a recurrence anywhere is caught by any reviewd test run.
- **Model retry policy** — `config.json` gains a `retry` stanza wired into
  both persona agents through the vision SDK's `Config.Retry` (fantasy
  HTTP-layer `MaxRetries` stays 0). Default when absent: enabled, 3
  attempts, 2s initial backoff (llama-server cold-start window), 30s cap,
  2.0x, jitter always on; a present stanza replaces the whole policy and
  `{"enabled": false}` kills retry. Proven E2E: a transient 500 on the
  first model call is retried and the view still reviews exactly once.
- **json-v1 regime watchdog (CI scope fix)** — the perpetually-red
  `no-jsonv2` job (red since 2026-09-29 for the transitive
  kaptinlin-via-fantasy blocker; the fantasy-free package set is provably
  empty) became a watchdog: GREEN while the `GOEXPERIMENT=none` failure is
  still exactly the documented kaptinlin chain, RED "blocker is GONE" when
  kaptinlin ships a dual-regime release (restore the full SDK subset then),
  RED "chain changed" if the failure shape ever differs. A weekly
  scheduled workflow re-runs the tree-wide grep plus the package-local
  guard tests, so a recurrence is caught within 7 days regardless of how
  it landed.
- **`doctor -json`** — machine-readable doctor report (`checks` with
  name/ok/detail plus `total`/`failed`) with the same exit-code contract;
  text output unchanged and still the default.
- **Pass-start disk probe + per-glob scan isolation** — `Pass` aborts with
  one clear error when the blob directory cannot take writes (re-creating a
  wiped dir instead of failing forever), and `ScanProject` now joins
  per-glob/per-file failures while still returning the healthy captures, so
  one bad glob no longer blinds the pass to the rest of a project.
- **site-monitor daemon-gate watch** — the fleet monitor counts
  `pass skipped, model endpoint unhealthy` lines in the visionreviewd
  journal over a 24h window and fires a critical desktop notification once
  per threshold crossing (default 3), reusing the existing notify path.
- **Decision records** — `docs/decisions/` opens with D1 (fold tolerates
  unknown event kinds) and D2 (no DI container; samber/do declined with
  explicit revisit triggers), plus the upstream jsonv2-blocker watch table,
  seventh-recurrence post-mortem, and the Q8_0-vs-smaller-quant open
  decision in `docs/DEPS.md`.
- **Tolerant fold for unknown event types** — `ApplyViewState` counts
  unrecognized events into `ViewState.UnknownEvents` instead of erroring
  (decision D1, 2026-10-31: journals are a lifetime asset; an old binary must
  fold a newer journal). Clears the 26-day-red
  `TestApplyViewStateIgnoresUnknownEventType` and the repo's last
  pinned-lint err113 finding.
- **`visionreviewd backup OUT`** — consistent journal snapshots via a single
  bbolt read transaction. Stop the daemon first (bbolt allows one writer
  handle); `-wait` bounds how long the command waits for the lock before
  failing. Restore by copying the snapshot back into a data dir; an E2E test
  proves replay of a restored journal is byte-identical to the original.
- **`visionreviewd doctor` journal probe** — doctor now fully reads the event
  journal and folds every stream, so format drift or a broken row fails
  doctor naming the offending event index, type, and stream. A journal held
  by a running daemon is skipped, a missing one reported as a fresh dataDir.

### Changed

- **go-cqrs-lite re-bumped to the coordinated upstream release** (decider
  v4.6.0, event v4.10.0, id v4.6.0, storage/bbolt v4.2.0, command v4.9.0,
  dispatcher v4.4.0, kv v4.3.0, metadata v4.7.0, query v4.8.0, record
  v4.5.0, snapshot v4.5.0) — absorbs the upstream fixes for the two defects
  this repo filed (bbolt `OpenWith(ReadOnly)` always failing, missing
  `serializableEvent` golden test; go-cqrs-lite #22/#23, both closed with
  tag references). Verified with the full matrix including a
  production-data gate: old-pin vs new-pin `visionreviewd events` output on
  a copy of the real journal is byte-identical.
- **Nix builds fixed on Go 1.27** — `buildGoModule` now overrides
  `go = pkgs.go_1_27` for both packages and the devShell/apps follow, so the
  `go 1.27` floor in go.mod no longer breaks nix builds.
- **Deduplication pass (art-dupl rounds 1–5)** — four harmful clone groups
  eliminated (per-map sorted-keys helpers → stdlib `slices.Sorted(maps.Keys)`,
  a2ui payload-decode error contract → `decodePayload`, the daemon prompt
  skeletons → `buildPrompt`, and the surface/catalog ID fallback rule →
  `defaultIDs`) plus the `-config` flag shared via `newConfigFlagSet`;
  re-baselined under art-dupl v0.7 (5 accepted idiom-level groups at `-t 2`,
  0 at `-t 3`). See `docs/DUPLICATION_POLICY.md`.
- **BREAKING: `ModelInfo.ID` is now `vision.ModelID`** — a branded type
  (`github.com/larsartmann/go-branded-id`) instead of `string`; `catalog`,
  `vision`, and `reviewd` each carry their own branded `ModelID`. Read the
  value with `.ID.Get()`. Zero-value `ModelInfo{}` literals are unaffected.
- **Go 1.27.4 required** — `go.mod` moves from 1.27.3 to 1.27.4 so CI and
  consumers pick up the toolchain that fixes GO-2026-6859 (net/http
  `MaxBytesReader` header race, reachable from the SDK).
- **go-cqrs-lite pins held at the last journal-safe set** (decider v4.7.1,
  event v4.13.0, id v4.6.2, storage/bbolt v4.2.2) — the November 2026
  auto-bump (id v4.7.1+) was declined and reverted: `StreamID.String()`
  began rendering a prefixed display form that storage/bbolt wrote into
  journal keys, which made every pre-bump journal silently unreadable
  (`LoadView` returned the initial state with no error) and forked new
  writes onto separate streams. Upstream defect: go-cqrs-lite#162. Rationale
  and revisit trigger: `docs/DEPS.md`.
- **fantasy pinned at v0.45.2** — v0.46.0 adds a post-step context abort
  that fails an in-flight review whose model call already completed,
  contradicting the daemon's pinned "a slow model call is progress"
  contract.

### Fixed

- **CI green again: three red required jobs root-caused** — (1) `nix-flake-check`
  was red because treefmt's `goimports` loads packages via the go toolchain
  and tried downloading go1.27.1 inside the network-less nix sandbox
  ("formatted 3 files (0 changed)" was the red herring); treefmt now drops
  goimports — import order stays enforced by the `gci` linter, gofumpt
  covers formatting without package loading. (2) `govulncheck` was red
  because `go 1.27.1` in go.mod pinned CI to a toolchain with ten open
  stdlib CVEs (fixed in 1.27.2/.3); the directive is now `go 1.27.3`
  (the flake's nixpkgs `go_1_27` already shipped 1.27.3). (3)
  `build-and-test` race failures were the two sessions' interleaved
  auto-commits mid-flight; the tree is fully race-green now.
- **Seventh json/v2 migration recurrence reverted (7 files)** — auto-commit
  `fad59ce` (Oct 11) re-migrated a2ui `component.go`/`messages.go`, reviewd
  `config.go`/`discover.go`/`fakeserver_test.go` (+ config/events test
  files) to `encoding/json/v2`/`jsontext`, including the `sendDataModel`
  `omitempty`→`omitzero` wire change from the Sep 13 incident. All restored
  to the v1 path Oct 31 (six of seven byte-identical to the blessed
  pre-recurrence state). The 2026-10-05 "tree-wide grep clean" claim is
  corrected: `fakeserver_test.go` had carried v2 imports since Sep 29
  unnoticed — the claim is annotated in that session's status doc, and the
  new guard tests make the check machine-enforced instead of
  memory-enforced.
- **Fifth go-auto-upgrade json/v2 recurrence reverted — and the guard it
  evaded restored.** On Sep 23 the daemon re-migrated five files to
  `encoding/json/v2`/`jsontext` imports (`internal/catalog/sync_test.go`,
  `internal/reviewd/{config_test,discover}.go`, a2ui
  `{component,conformance}_test.go`), silently switching them to v2
  semantics and breaking the SDK's `GOEXPERIMENT=none` build. The imports
  are back on `encoding/json` and — root cause of the leak — the depguard
  `encoding/json/v2`/`jsontext` deny list (dropped by the 2026-07-28 lint
  config rework) is restored in `.golangci.yaml`. Both regimes re-verified
  green, and the CI grep guard is green again.
- **Master lint restored to 0 issues** (was 15 red findings, invisible
  because direct pushes bypass branch protection): stale `//nolint:gosec`
  and `//nolint:exhaustruct` directives whose linter names changed, wsl
  whitespace, explicit zero-value fields for the reviewd `sourceURLs`/
  `Captured.SourceURL` additions, and documented
  `//nolint:tagliatelle` on the `sourceURL`/`sourceURLs` journaled wire keys
  (renaming would break existing journals and user configs).
- **Corrupt journals are no longer mislabeled as locked** — the journal lock
  probe treated every open error as "held by another process"; it now
  reports held only for a genuine lock timeout, so a broken journal fails
  with its real cause.
- **Replay parsed stream addresses from the display form** — `StreamID`
  values feeding `parseStreamAddress` and the INDEX sort order now go
  through `.Get()` (the storage-key form); `.String()` is display-only. The
  fix is correct under both the pinned and the newer key regimes.
- **Eighth json/v2 migration recurrence reverted (15 files)** — auto-commits
  `5f6cbbe` (Oct 31) and `93999c3` (Nov 28) re-migrated reviewd
  (`config.go`, `discover.go`, `health.go`, tests), the daemon CLI, and a2ui
  (`component.go`, `messages.go`, tests) to `encoding/json/v2`/`jsontext`,
  bypassing `.go-auto-upgrade.json`. All restored to the v1 path after a
  hunk-by-hunk audit; the module-wide guard tests are the reliable backstop.
- **cqrs-lint gate green** — `buildflow -s cqrs-lint` reports zero findings
  (2026-11-28); deliberate exceptions carry dated inline suppressions.

## [0.7.0] - 2026-09-07

### Added

- **Journal format regression protection** — a frozen golden journal
  (`internal/reviewd/testdata/golden-journal.bbolt`, provenance and
  regeneration recipe alongside it) pins the on-disk event-store format:
  dependency bumps that would change how existing visionreviewd journals
  read now fail tests instead of corrupting user data. Covers the ViewState
  fold, payload decode, the raw CBOR wire envelope, payload JSON tags, and
  a fuzz target over the decode path.

### Changed

- **go-cqrs-lite bumped across all 14 consumed sub-modules** (decider
  v4.5.0, event v4.9.0, storage/bbolt v4.1.0, command v4.8.1, ...) and the
  daemon migrated to the `LoadRef`/`ExecuteRef` stream-ref APIs that
  survive the upcoming v5. Journal readability across the bump is
  machine-pinned (see Added).
- **golangci-lint config rework, Go toolchain 1.26.7, `GOEXPERIMENT=jsonv2`
  pinned** — builds that include the daemon (and its event store) require
  the encoding/json/v2 experiment; the SDK subset still builds under both
  regimes.

### Fixed

- **`visionreviewd compare` ran under the review persona** — comparisons
  now run under their own persona agent with the compare system prompt;
  the prompt contract (headings, order, final `Score: N/10` line) is
  pinned by tests so score extraction stays reliable.

## [0.6.2] - 2026-08-18

### Added

- **A2UI sub package (`pkg/vision/a2ui`)** — Go support for the
  [A2UI protocol](https://a2ui.org/) (v0.9.1) — to our knowledge the only
  A2UI SDK in Go driven by vision (other Go A2UI libraries exist, but none
  turn screenshots into surfaces). `a2ui.Generate` turns screenshots into
  complete, validated A2UI surfaces through any of the SDK's 800+ vision
  models (`vision.AnalyzeStructured[SurfaceSpec]` + a basic-catalog-grounded
  prompt). The package also stands alone: typed wire messages for all four
  message kinds with a JSON Lines codec, `Compile` from the LLM-facing
  `SurfaceSpec` inference format, `Validate` structural checks (root, unique
  IDs, resolvable refs, cycles, surface lifecycle), component constructors
  for all 18 basic-catalog kinds, and `Bind`/`Literal` dynamic values. Ships
  with a BDD suite, official-schema conformance tests, fuzz targets,
  benchmarks, and `examples/a2ui`.
- **Official-schema conformance suite** — the official A2UI v0.9.1 JSON
  schemas are pinned verbatim under `pkg/vision/a2ui/testdata/official/`
  (upstream commit `29b715fa`, provenance + refresh procedure documented) and
  every test run validates compiled output, all four message kinds, and all
  18 builders against them (`conformance_test.go`, positive control
  included, so the suite cannot pass vacuously). Uses
  `santhosh-tekuri/jsonschema/v6` — `kaptinlin/jsonschema` v0.9.8 cannot
  compile the official schemas at all (its exact-number decoder rejects
  non-number values decoded into `any`, killing every string `const`/`enum`).
- **`Decompile`** — folds a wire message stream back into a `SurfaceSpec`
  (RFC 6901 pointer writes/removes for data-model edits), enabling edit
  round-trips and surface diffing; rejects non-representable streams with the
  `ErrDecompile` sentinel.
- **All 18 basic-catalog builders** — constructors for the remaining ten
  kinds (CheckBox, ChoicePicker, DateTimeInput, Slider, Tabs, TextField,
  List, Modal, AudioPlayer, Video) plus `Tab`/`ChoicePickerOption` types and
  enum constants; every builder's wire output is schema-checked.
- **`GenerateOptions.Theme` + `DataModel`** — theme passthrough when the
  model emitted none; data-model seeding with model keys winning.
- **CLI `-a2ui` flag** — `vision -a2ui mockup.png > surface.jsonl`: JSON
  Lines on stdout (pipeable), status on stderr. Verified end-to-end against
  a real llama-server model (22-component surface, all lines valid against
  the official schema).
- **Codec fuzzing + benchmarks** — four fuzz targets over
  `UnmarshalMessage`/`UnmarshalJSONL`/`Component`/`ChildList` (~1M execs,
  zero failures) and benchmarks for `MarshalJSONL`/`Validate`/
  `UnmarshalMessage`/`Decompile` plus tested `Example` functions.
- **llama readiness gate** — the NixOS llama unit now probes `/health` via
  `ExecStartPost` (retries up to 1 h) with `TimeoutStartSec=infinity`, so a
  first start downloading the ~10 GB model no longer races the daemon's
  first pass; the enabled-module flake check asserts the probe exists.
- **`no-jsonv2` CI job** — locks in the consumer guarantee that the SDK
  (everything except the daemon, whose go-cqrs-lite dependency needs the
  jsonv2 experiment) builds, vets, and tests under the DEFAULT Go regime.
- **Docs: A2UI, BuildFlow, glossary, activation** — `docs/A2UI.md` (wire vs
  inference formats, lifecycle, error taxonomy, real-model quirks),
  `docs/BUILDFLOW.md` (OOM evidence + retry policy, json/v2 guard
  explainer, lint-noise policy), `pkg/vision/a2ui/README.md` for pkg.go.dev
  browsers, visionreviewd + a2ui vocabulary in `docs/DOMAIN_LANGUAGE.md`,
  a2ui judgment calls in `docs/DUPLICATION_POLICY.md`, and worked activation
  examples in `docs/activation/`.
- **Replay coverage** — round-trip + BDD specs proving a
  manual-compare-only stream replays byte-identically after wiping the
  reviews directory; structured-stream partial-malformed tolerance test.

### Changed

- **Lint guard against json/v2 import drift** — depguard now denies
  `encoding/json/v2` and `encoding/json/jsontext` imports with an explanatory
  message. The go-auto-upgrade daemon has broken compilation four documented
  times migrating to those paths (`jsontext.Encoder` has no `SetIndent`);
  this repo deliberately imports only `encoding/json`, which transparently
  supports both the default and `GOEXPERIMENT=jsonv2` regimes. The CI grep
  guard (first step of `build-and-test`, `--untracked`-aware, probe-verified
  both directions) closes the non-lint path.
- **A2UI wire semantics decided** — `UpdateDataModel` now distinguishes
  explicit `"value": null` (a write) from an omitted `value` (a remove) via
  key-presence decoding; `UnmarshalMessage` rejects unknown top-level keys
  (schema parity, `additionalProperties: false`) while staying lenient
  inside payloads for forward compatibility.
- **exhaustruct narrowed to 13 named wire/inference types** (+
  `ValidationIssue`) — new a2ui types are no longer auto-excluded from
  exhaustiveness checks.
- **`*`-nested property unwrap in `Generate`** — caption-tuned fine-tunes
  (nsfwcaption Qwen-VL family) emit most components' props under a literal
  `"*"` key; `Generate` unwraps a properties object that is exactly one
  `"*"` entry before compiling (repair, then validate).
- **Prompt hardening** — `BuildPrompt` signatures reworded to `(required, ...)`
  notation with a legend and concrete example; pinned against the official
  catalog so drift fails the build.
- **vendorHash extracted to `vendorHash.nix`** — dependency bumps now touch
  exactly one line (update procedure documented in the file).
- **Lint-noise policy with configs** — markdownlint (`.markdownlint.json` +
  `.markdownlint-cli2.yaml` historical ignores) and codespell (`.codespellrc`)
  are configured with recorded verdicts; living docs lint clean.
- **go-licenses in the devShell.**

### Fixed

- **Overclaimed uniqueness wording reworded** — README, CHANGELOG, and the
  a2ui package doc said the messages "validate against the official v0.9.1
  schemas" and that this is "the only agent-side SDK in Go"; neither claim
  was machine-verified (the schema-conformance test is a tracked TODO).
  Docs now claim the defensible: v0.9.1 message shapes implemented, only
  Go A2UI SDK driven by vision.
- **Living docs re-synced (docs-health audit)** — ROADMAP "Near-term
  direction" still listed the CI lint-config fix as open (it shipped in
  v0.6.0/v0.6.1); TODO_LIST had dropped routed items (DOMAIN_LANGUAGE
  glossary, llama readiness gate, replay round-trip tests, json/v2 defense
  layers) and gained the harvested 2026-08-18 audit queue; AGENTS.md now
  documents the `archived/` snapshot convention and scopes the
  art-dupl "0 clones" claim to pre-a2ui state.
- **"19 kinds" catalog misclaim** — the A2UI basic catalog has 18 component
  kinds, not 19 (fixed in two AGENTS.md places and the package doc); the
  prompt-signature pin test caught `Tabs` missing from `BuildPrompt` and it
  was added with true catalog props.
- **Score duplication in view reviews** — the rendered header's Score bullet
  duplicated the model's in-body "Score: N/10" line; view reviews now strip
  in-body score lines (`StripScoreLines`), comparisons keep them (their
  header carries no score bullet). Verified by wipe + replay.
- **CHANGELOG `[0.4.0]` duplicate `Changed` section** — the second block's
  bullets were merged into the first (found by the markdownlint pass).

## [0.6.1] - 2026-08-17

### Fixed

- **CI workflow green again** (module content is identical to v0.6.0; only
  the workflow changed). Three stacked causes resolved: the wrapcheck
  schema keys rejected by `golangci-lint config verify` (fixed in v0.6.0),
  the missing `GOEXPERIMENT=jsonv2` on every package-loading CI job (the
  daemon's go-cqrs-lite dependency imports `encoding/json/v2`, which the
  default toolchain excludes — local dev already set it via `go env`), and
  `golangci-lint-action` v6, which cannot run golangci-lint v2 at all and
  silently resolved `version: latest` to a stale v1.64.8 binary built with
  go1.24. The action is now v7.0.1 with the linter pinned to v2.12.2.

## [0.6.0] - 2026-08-17

### Added

- **visionreviewd daemon** — event-sourced UI review daemon (`internal/reviewd`,
  `cmd/visionreviewd`) on top of the SDK: scans configured screenshot globs,
  dedupes by SHA-256, archives captures in a content-addressed blob store,
  auto-compares BEFORE→AFTER on changes, reviews with an OpenAI-compatible
  local model, and writes markdown reviews plus a per-project INDEX with score
  trends. All activity is recorded as `view.captured` / `view.reviewed` /
  `view.compared` events on bbolt via go-cqrs-lite.
- **Daemon loop** — immediate pass plus interval ticker, per-pass failures
  logged-and-continued, clean SIGINT/SIGTERM shutdown.
- **CLI** — `visionreviewd run|once|discover|compare|events|replay|doctor|version`
  with testable parsing and distinct usage/failed exit codes.
- **events + replay** — journal browsing with `-project/-view/-type/-last`
  filters, and deterministic rebuild of the whole reviews directory from the
  event log (byte-identical output; INDEX timestamps derive from data, not
  wall clock).
- **doctor** — health checks for config, data/reviews writability, glob match
  counts, and the model endpoint's `/models` listing; exit code reflects
  failures.
- **E2E fake model server** — Review and Compare verified through the real
  openaicompat provider against an httptest OpenAI-compatible endpoint.
- **Nix packaging** — `packages.visionreviewd` (buildGoModule, version via
  ldflags) and `nixosModules.visionreviewd` with a hardened DynamicUser
  service plus an optional, default-disabled llama-server unit (port 8390).
  Both Go packages set `GOEXPERIMENT=jsonv2` in the build env because
  go-cqrs-lite imports `encoding/json/v2`.
- **Docs** — SystemNix activation guide (`docs/visionreviewd-systemnix.md`)
  and an example daemon config (`docs/visionreviewd-config.example.json`).
- **Docs (docs-health audit)** — every August 2026 status report and plan
  annotated inline with per-item resolutions (commit-hash markers);
  fully-executed artifacts archived under `docs/status/archived/` and
  `docs/planning/archived/` (visionreviewd plan v2, T2–T6 snapshot, catwalk
  plan, daemon plan v1); living docs rebuilt from verified open items —
  TODO_LIST re-harvested, ROADMAP re-routed (daemon operations + catalog
  polish sections; shipped "diff analysis" removed), AGENTS.md gained a
  verification matrix, `nix build .#visionreviewd`, the mock-field-priority
  note, an `docs/ERROR_DESIGN.md` link, and the corrected 16-kind `ErrorKind`
  list; README now links the error-design document.
- **CI: daemon surface in `nix flake check`** — three new Linux checks:
  `visionreviewd` (package build), `visionreviewd-version-smoke` (runs the
  binary's `version` command, catching the silent-empty-build class), and
  `nixos-module-enabled`/`nixos-module-disabled` (NixOS module evaluation
  both ways; the enabled case forces the systemd unit's ExecStart).
- **Testable godoc examples** — `ExampleWrap`/`ExampleIsRetryable` in
  `pkg/errors` (errors.AsType extraction + retry decision) and
  `ExampleConfig_validate` in `pkg/vision` (enriched sentinel messages that
  still satisfy `errors.Is`).
- **`internal/cli` tests** — `NewAgent` error paths (asserts the
  `temperature=%.2f` context and sentinel matching) and `RequireArgc`
  (subprocess-reexec exit-code check).
- **flake meta** — both packages gained `meta.homepage` and
  `meta.platforms`.

### Changed

- **INDEX "Updated" column now reflects reviews** — `ViewState.UpdatedAt()`
  reports the review time when the current capture was reviewed (falling back
  to the capture time otherwise), in both the pass-time INDEX refresh and
  Replay, so replay output stays byte-identical.
- **`Pipeline.Pass` fails fast on a cancelled context** — projects and views
  are skipped with explicit "skipped, pass context done" errors instead of
  churning through model calls; the INDEX refresh is skipped on a dead
  context.
- **Daemon CLI deduplication** — `parseConfigFlag`,
  `openConfiguredPipeline`, and `closeStore` extract the shared command
  prologues (once/run/replay/doctor); `ReviewsDirPermission` and
  `ReviewsFilePermission` are exported from `internal/reviewd` so doctor
  probes can never drift from the Writer's modes.
- **Wrapcheck config migrated to the golangci-lint v2 schema** —
  `ignoreSigs`/`ignore-type-assert-ok` (rejected by `golangci-lint config
  verify`, red CI since v0.5.0) became `extra-ignore-sigs`, which adds to the
  default list; four now-redundant `//nolint:wrapcheck` directives removed.
- **doctor reports endpoint read/close failures through the check output** —
  `checkModelEndpoint` reads and closes the response body eagerly and routes
  every failure into the check detail instead of writing to `os.Stderr`
  directly, bypassing the command's injected writers.
- **Codespell-clean wording** — "unparseable" reworded to "malformed" in
  daemon messages, comments, and tests.
- **`docs/DUPLICATION_POLICY.md` refreshed** — re-ran art-dupl over the
  daemon code, extracted the three actionable clones, and recorded the one
  accepted intentional 6-line pair.

### Fixed

- **Brittle `gemini-2.5-flash` catalog test** — the test now picks whatever
  model the catalog lists under the normalized provider instead of
  hardcoding an ID that breaks on catwalk data updates.
- **`/visionreviewd` build artifact** — `.gitignore` now anchors the daemon
  binary so it cannot be committed accidentally.
- **Documentation corrections** — AGENTS.md understated `ErrorKind` (listed
  14 of 16 kinds); ROADMAP/TODO_LIST claimed the ghost tag `v0.3.0` had been
  deleted, but both `v0.2.1` and `v0.3.0` still exist on `origin` pointing
  at `d5dda4b` (verified 2026-08-16). The docs now match the remote state;
  tag cleanup is tracked in TODO_LIST "Release mechanics".

### Removed

- **`doctorCheckExtra`** — the magic constant duplicating knowledge of the
  doctor check count; the capacity hint now derives from the project count.

## [0.5.1] - 2026-08-12

### Fixed

- **Critical: `.gitignore` blocked `pkg/vision/` files from being committed.**
  The pattern `vision` (without leading `/`) matched the `pkg/vision/` directory,
  silently preventing `modelinfo.go`, `modelinfo_test.go`, `cost_pricing_test.go`,
  and three `cmd/vision/` catalog-integration files from being included in the
  v0.5.0 tag. The published v0.5.0 module was uncompilable as a result
  (`undefined: ModelInfo`). Fixed by anchoring binary patterns to the repo root
  (`/vision`, `/vision-cli`, `/error-handling`). All previously-blocked files are
  now tracked.

## [0.5.0] - 2026-08-12

### Added

- **Catwalk model catalog integration** — `internal/catalog` package provides
  model discovery over [charm.land/catwalk](https://github.com/charmbracelet/catwalk),
  bringing 40+ providers and 800+ vision-capable models. The CLI now supports
  `-list-providers`, `-list-models`, `-provider-info` flags and catalog-driven
  provider construction via `BuildProvider`.
- **`pkg/vision.ModelInfo`** — public SDK type for model metadata (pricing,
  context window, capabilities). Set `Config.ModelInfo` to auto-configure
  `MaxOutputTokens` from catalog defaults and enable cost tracking.
- **`CostTracker.SetPricing` / `CostTracker.CostUSD`** — track real dollar
  costs based on catalog pricing data. `NewAgentWithCostTracker` auto-wires
  pricing from `Config.ModelInfo`.
- **Model ID suggestions** — when a model ID isn't in the catalog, the CLI
  suggests the closest match by edit distance.
- **Remote catalog sync** — set `CATWALK_URL` to enable ETag-based remote
  catalog updates with local file caching and embedded fallback.
- **Structured parse error tests** — `TestAnalyzeStructuredStreamUnmarshalFailure`
  and `TestAnalyzeStructuredUnmarshalFailure` cover the streaming and
  non-streaming unmarshal failure paths. The mock model now supports
  `streamObjectFunc` and `generateObjectResponse` fields for injecting malformed
  objects into both paths.
- **Validation error tests** — `TestValidationErrorsIncludeOffendingValues`
  (7 table cases) verifies that every ranged sentinel in `Config.Validate`
  includes the offending value in the message while preserving `errors.Is`
  matching. `TestNoModelReturnsBareSentinel` confirms the model-missing path
  returns an unwrapped sentinel.
- **Enriched error-handling example** — `examples/error-handling/main.go` now
  demonstrates both error categories: config validation sentinels (via
  `errors.Is`) and classified model errors (via `errors.AsType`).

### Changed

- **Config.Validate enriched** — all 6 ranged validation sentinels now wrap
  with the offending value: `fmt.Errorf("%w: got %v, want ...", sentinel, val)`.
  `errors.Is` still matches the sentinel; the message is self-diagnosing (e.g.
  `"vision agent: temperature must be between 0.0 and 2.0: got 3.50"`).
- **LoadImageFromURL context** — bare `return nil, err` paths now wrap with the
  URL: `fmt.Errorf("download image from %q: %w", url, err)`.
- **Agent construction context** — `NewAgentWithCostTracker` and
  `ScreenshotAnalyzer.agent()` failures now include operation context instead of
  bare propagation.

### Fixed

- **Provider alias in ModelInfo lookup** — `FindModelInProvider` now normalizes
  the provider name (`google` → `gemini`) before catalog lookup, so ModelInfo
  is correctly populated for the Google Gemini provider.
- **Remote sync timeout** — `CATWALK_URL` sync now uses a 5-second context
  timeout instead of the catwalk client default (30s), preventing long startup
  delays when the remote server is unreachable.
- **Duplicate mock model** — `integrationMockModel` removed; integration tests
  now reuse the existing `cliMockModel`.
- **Usage hints** — CLI help text now lists specific provider env var names
  (OPENAI_API_KEY, ANTHROPIC_API_KEY, etc.) instead of a generic message.
- **Silent unmarshal swallow in AnalyzeStructuredStream** — the final-object
  unmarshal error in `ObjectStreamPartTypeFinish` was discarded with
  `_ = visionutil.UnmarshalToType(...)`. It now returns a `KindStructuredParse`
  `*ModelError` so callers can detect and handle parse failures.
- **BDD test assertions** — `gomega.Equal(sentinel)` updated to
  `gomega.MatchError(sentinel)` + `ContainSubstring` to correctly match wrapped
  sentinels via `errors.Is`.

> **Known issues carried forward (not yet fixed):**
>
> - **Tag anomaly (partial).** `v0.2.1` (below) still points to commit
>   `d5dda4b`, a pre-`[0.2.0]` ancestor, and does not represent a real release.
>   The `v0.3.0` ghost was deleted in `[0.4.0]` (see that section). Deleting
>   `v0.2.1` too is deferred — destructive remote-tag op with no functional
>   impact (it sorts below `[0.2.0]`/`[0.4.0]`).

## [0.4.0] - 2026-07-28

> **Release note — tag cleanup.** The `v0.3.0` tag was a ghost: it pointed at
> commit `d5dda4b` ("Improve test formatting and readability across vision
> package", dated 2026-04-27), an ancestor of `[0.2.0]` (`003a256`, 2026-07-23),
> and never represented a real release. As part of this release the bogus
> `v0.3.0` tag was deleted (local + remote) and the real post-v0.2.0 body of
> work ships here. It ships as `[0.4.0]` rather than a fresh `v0.3.0` because
> `v0.3.0` is permanently burned on `proxy.golang.org` as `d5dda4b`; reusing
> the number would cause checksum mismatches for any consumer who already
> resolved the ghost. `v0.2.1` remains a ghost on the same commit for now (see
> "Known issues" above).

### Added

- **Config.Retry** — optional `*RetryConfig` field on `Config` that enables
  vision-layer automatic retry of transient failures across all non-streaming
  analysis methods (Analyze, AnalyzeConversation, AnalyzeStructured,
  AnalyzeBatch). Composes with `MaxRetries` (fantasy HTTP-layer retry) for
  layered retry. Streaming methods do not auto-retry (ambiguous delta
  semantics).
- **Config.Preprocess** — optional `*PreprocessConfig` field on `Config` that
  auto-resizes images before every `Analyze*` call. `PreprocessImage` function
  and `ScreenshotAnalyzer.WithMaxDimension` builder also added. `JPEGQuality`
  is now wired through the full resize/encode path.
- **Image compression** — `CompressImage(img, quality)` re-encodes JPEGs at a
  lower quality without resizing (PNG input preserves its format).
- **NewAgentWithCostTracker** — convenience constructor that auto-wires a
  `CostTracker` into `Hooks.OnFinish`, composing with any user-supplied hooks.
- **New ErrorKinds** — `KindNotImplemented` (HTTP 501, not retryable),
  `KindServiceUnavailable` (HTTP 503, retryable), `KindContentFilter` (content
  policy rejection from 400 with signal-phrase detection, not retryable).
- **CLI tests** — `cmd/vision/main_test.go` covering `adviceForKind`,
  `buildConfig`, `parseTimeout`, `createProvider` error paths, and a full
  `parseFlags` table (defaults, all flags, `-version`, missing args, unknown
  flag). `parseFlags` was refactored to accept a `*flag.FlagSet` and return
  errors instead of calling `os.Exit`, enabling isolated testing.
- **Coverage for new code** — `mediaTypeFromExtension` table test, BMP
  decode→resize roundtrip, `PreprocessImage` passthrough, `Config.Preprocess`
  end-to-end wiring in `Analyze`/`AnalyzeStructured`, `NewAgentWithCostTracker`
  nil-`RawResponse` contract, `contentFilter` signal detection, 501/503 via full
  `Analyze` path, and a genuine `AnalyzeBatch` mixed success+error test.
- **BDD error-classification specs** — `error_classification_bdd_test.go` with
  10 table entries covering consumer retry decisions via Ginkgo.
- **Batch classified-error tests** — `AnalyzeBatch` per-image error
  classification verified.
- **`examples/error-handling/main.go`** — consumer-facing example showing
  `errors.AsType[*ModelError]` → kind-lookup pattern.
- **CI workflow** — `.github/workflows/ci.yml` with build, vet, race test,
  coverage gate (≥70%), lint, format check, **plus** a `go mod tidy` diff
  check, a `golangci-lint config verify` step, and a dedicated
  `nix-flake-check` job.
- **Hooks across all analysis methods** — `OnStart`/`OnFinish`/`OnError` now
  fire in `AnalyzeConversation`, `AnalyzeConversationStream`,
  `AnalyzeStructured`, and `AnalyzeStructuredStream` (previously only
  `Analyze`/`AnalyzeStream`). Structured methods use a synthesized
  `*AnalyzeResult` — see `AnalyzeResult.RawResponse` doc for the nil contract.
- **Retry middleware** — `WithRetry[T]` generic function with `RetryConfig`
  (exponential backoff + jitter, honors `IsRetryable()`). Zero-value
  `RetryConfig` falls back to `DefaultRetryConfig()` (3 attempts).
- **Cost tracking** — `CostTracker` thread-safe token accumulator;
  `NewCostTracker()`, `Add`, `AddResult`, `Total`, `Calls`. Integrates with
  `Hooks.OnFinish` via `AddResult`.
- **Image preprocessing** — `ResizeImage` Catmull-Rom downscale
  (aspect-preserving, longest-side cap); decodes PNG/JPEG/WebP/GIF.
- **Custom HTTP client** — `LoadImageFromURLWithClient` variant of
  `LoadImageFromURL` accepting a `*http.Client` (proxies, timeouts, TLS).
- **`MediaTypeBMP`** constant added to the `MediaType` enum.
- **`Conversation.Clear`** — resets message history, returns the same instance.
- **`ScreenshotAnalyzer.WithHooks`** — fluent builder method with cache
  invalidation.
- **Advanced config capabilities (fantasy passthrough):** `Config.Tools`,
  `Config.ToolChoice`, `Config.StopConditions`, `Config.PrepareStep`,
  `Config.Headers`, `Config.UserAgent`.
- **CLI providers** — Anthropic (`ANTHROPIC_API_KEY`), Google (Application
  Default Credentials), `openaicompat` (`OPENAICOMPAT_BASE_URL`) added to the
  CLI (build-verified; no runtime credentials tested).
- **CLI `-structured` flag** — built-in `uiReview` schema producing structured
  JSON output.
- **Fuzz tests** — `FuzzDetectImageFormat`, `FuzzDecodeBase64Flex`.
- **Examples** — `examples/conversation`, `examples/batch`, `examples/hooks`,
  `examples/structured-stream`, `examples/url-loading`.
- `.editorconfig` for consistent formatting across editors.

### Changed

- **Retry tests are fast and deterministic** — removed `MaxRetries: 1` from the
  vision-layer retry tests (it was enabling fantasy's ~5s HTTP backoff on every
  retryable mock call). Vision-layer retry is now exercised in isolation with
  exact call-count assertions. Full race suite dropped from ~11s to ~3.6s.
- **Shared encode path** — `ResizeImage`/`ResizeImageWithQuality`/`CompressImage`
  now share a single `encodeImage` helper; PNG output uses `BestCompression`.
- **License metadata corrected** — `flake.nix` now reads `licenses.unfree`
  matching the PROPRIETARY `LICENSE` file. The `[0.2.0]` false claim is
  resolved.
- **BMP decoder registered** — `golang.org/x/image/bmp` blank import added to
  `preprocess.go`, so `image.Decode` can decode BMP. Previously BMP was
  detected by magic bytes but could not be decoded for resize.
- **`mediaTypeFromExtension` now has explicit known-extension table** — PNG,
  JPEG, GIF, WebP, BMP are matched deterministically before falling back to
  system-dependent `mime.TypeByExtension`. A `.bmp` file is no longer
  mislabeled as PNG.
- **Model parameter duplication eliminated** — `applyModelParamsAgentCall` and
  `applyModelParamsStreamCall` replaced by a single `Config.optionalParams()`
  helper used across all 4 call sites (vision.go + structured.go).
- **golangci-lint config: `nolintlint` tightened** with `require-explanation:
true`; all `//nolint:` directives now carry explanations. `funlen` config
  fixed for v2 schema. `golangci-lint config verify` passes.
- `AnalyzeConversationStream` now uses the shared `validateAnalyzeInput`
  helper (was inline `prompt == ""` + `requireImages` checks).
- AGENTS.md rewritten: all deprecated `just` command references replaced with
  flake equivalents; `GOWORK=off` requirement documented.
- golangci-lint config: depguard `$module` variable replaced with the
  hardcoded module path (works around a golangci-lint v2 regression);
  6 dead `//nolint:legacyerrors` directives removed; project-wide lint issues
  driven from 39 to 0.
- **cmd/vision coverage 37.9% → 73.3%** — added tests for `loadImages`,
  `printJSON`, `printText`, `runAnalysis` (text/json/stream/structured branches),
  `runStructured`, `createProvider` (openaicompat happy + missing-baseURL),
  and `printAnalysisError` (classified + unclassified).
- **`infertypeargs` cleanup** — removed unnecessary explicit `[testReview]` type
  arguments from `AnalyzeStructuredStream` calls where Go can infer T from the
  callback; kept them where `nil` callbacks prevent inference.
- **DOMAIN_LANGUAGE.md updated** — added `CompressImage`, `ResizeImageWithQuality`,
  `encodeImage`, `parseFlags`, two-layer retry architecture note, and CLI context.
- **README snippets compile-verified** — all 13 Go code blocks extracted and
  built against the real module; every API call, type, and method signature is
  correct.

### Removed

- **`applyModelParamsAgentCall` / `applyModelParamsStreamCall`** — replaced by
  `Config.optionalParams()`.
- **Dead `errTestNoop` sentinel** — removed from `pkg/errors/model_test.go`.
- **`wrapNoop`** — replaced by `wrapChain` (real `fmt.Errorf("%w")` wrapper)
  that actually tests error-chain traversal through classification.
- **`wrapWithPrompt`** function — deleted from `vision.go`; `ScreenshotAnalyzer`
  call sites now return config-validation errors directly (model errors are
  already classified via delegation).
- **`applyOptionalPointers`** helper — replaced with direct field assignment in
  `applyModelParamsAgentCall` / `applyModelParamsStreamCall`.

### Fixed

- **Broken `examples/error-handling/main.go`** — `handleError` called `log.Fatalf`
  on every path (even successful advice printing) and had a dead `!found` branch.
  Rewritten as `printModelError` that prints advice to stderr and lets the caller
  decide the exit code. No more always-exit-1 consumer example.
- **`isContentFilterRejection` false positive** — the bare `"safety"` signal
  matched benign provider messages (e.g. "safety-related best practice"). Replaced
  with specific phrases (`"safety filter"`, `"safety policy"`, `"blocked for
safety"`, `"removed for safety"`) that only match real content-policy rejections.
- **Stale `version` constant** — `cmd/vision/main.go` hardcoded `"0.2.0"` despite
  `[Unreleased]` features. Changed to `var version = "0.3.0-dev"` (honest for
  unreleased) and wired `-ldflags "-X main.version=..."` in `flake.nix` so tagged
  builds inject the real semver.
- **Lint gate fully clean** — fixed `testifylint: float-compare` (3×
  `require.InDelta` → `require.InEpsilon`), `internal/cli/helpers.go`
  `nlreturn`+`wsl_v5`, `examples/openai` `golines`, and all stale
  `examples/error-handling` formatting warnings.
- **`CompressImage` edge case** — now returns the original image unchanged when
  re-encoding would not shrink it (e.g. compressing an already-low-quality JPEG
  at a higher quality), instead of silently inflating it.
- `LoadImageFromURL` now runs `ValidateImage` after download, rejecting non-image
  response bodies.
- ScreenshotAnalyzer cache invalidation: all `With*` builder methods now set
  `cachedAgent = nil`.

## [0.3.0] - 2026-07-27

> **Tag anomaly (resolved in `[0.4.0]`).** This tag pointed to commit
> `d5dda4b` ("Improve test formatting and readability across vision package",
> dated 2026-04-27), an **ancestor** of `[0.2.0]`. It never represented a real
> release. The tag was **deleted** in `[0.4.0]`; the real post-v0.2.0 work ships
> there. Kept here as a historical record — the version number is permanently
> burned on `proxy.golang.org` as `d5dda4b`.

### Changed

- Test formatting and readability improvements across the vision package (same
  commit as `[0.2.1]`).

## [0.2.1] - 2026-07-27

> **Tag anomaly:** this tag points to the **same commit** as `[0.3.0]`
> (`d5dda4b`). See the note under `[0.3.0]`.

### Changed

- Test formatting and readability improvements across the vision package.

## [0.2.0] - 2026-07-23

### Added

- **Structured output:** package-level generic functions `AnalyzeStructured[T]` and `AnalyzeStructuredStream[T]` that generate a JSON schema from `T` and return a typed `*fantasy.ObjectResult[T]`
- **Multi-turn conversation:** `Conversation` type (`NewConversation`, `AddUserMessage`, `AddAssistantMessage`, `Messages`, `Len`) plus `AnalyzeConversation`/`AnalyzeConversationStream` methods for follow-up questions with history
- **Batch analysis:** `AnalyzeBatch` analyzes many images concurrently with bounded concurrency (semaphore), per-image error capture, and ordered results
- **Lifecycle hooks:** `Hooks` struct with `OnStart`, `OnFinish`, and `OnError` callbacks for logging/metrics; nil-safe and synchronous
- **Classified model errors:** centralized `pkg/errors` package with `ModelError`, 11 `ErrorKind` categories, `IsRetryable()`, `Unwrap()`, `Wrap`, and `Classify` — re-exported from `pkg/vision` as `vision.ModelError`, `vision.Classify`, and `vision.IsRetryable` (the taxonomy has since grown to 16 kinds; see [`docs/ERROR_DESIGN.md`](docs/ERROR_DESIGN.md))
- **Screenshot analyzer:** fluent `ScreenshotAnalyzer` builder with `With*` methods and `AnalyzeScreenshot`/`AnalyzeScreenshots`/`AnalyzeScreenshotImages`/`AnalyzeConversation` convenience methods; all builders invalidate the cached agent
- **CLI tool:** `cmd/vision` with flags for provider, model, prompt, system prompt, streaming, temperature, max tokens, timeout, JSON output, and version; prints actionable advice for classified model errors
- **Image loading:** `LoadImageFromURL`, `LoadImageFromBase64`, `LoadImageFromReader`, and `NewImageSource` constructors alongside `LoadImageFromFile`
- **Image validation:** `ValidateImage`, `IsValidImage`, and `DetectImageFormat` via magic-byte signatures (PNG, JPEG, GIF, WebP)
- **Extra config fields:** `TopP`, `TopK`, `PresencePenalty`, `FrequencyPenalty`, `MaxRetries`, `RequestTimeout`, and `Hooks` on `Config`
- `Analyzer` interface with `Analyze`/`AnalyzeStream` methods for consumer testability
- `ScreenshotAnalyzer` now implements the `Analyzer` interface
- `MediaType` defined string type with constants (`MediaTypePNG`, `MediaTypeJPEG`, `MediaTypeGIF`, `MediaTypeWebP`)
- `NewImageSource` constructor with empty-data validation
- `ErrEmptyImageData` sentinel error for empty image data
- `ErrImageTooLarge` sentinel error for oversized images
- `io.LimitReader` in `LoadImageFromReader` with 50 MB cap to prevent OOM
- BDD test suite using Ginkgo/Gomega for user-facing behavior specs
- Compile-time interface checks for `Agent` and `ScreenshotAnalyzer`

### Changed

- CLI `-json` output now uses camelCase keys (`inputTokens`, `outputTokens`, `totalTokens`)
- CLI provider/env-var errors now use wrapped sentinel errors (inspectable via `errors.Is`)
- golangci-lint config scoped `forbidigo`, `ireturn`, and `mnd` to library code only; application paths (`cmd/`, `examples/`, `internal/cli/`) are excluded where the pattern is intentional
- `MediaType` changed from `string` constants to defined type `type MediaType string`
- `LoadImageFromReader` signature changed from `string` to `MediaType` for mediaType param
- `AnalyzeStream` now uses `strings.Builder` instead of string concatenation (O(n) vs O(n^2))
- `Analyze`/`AnalyzeStream` only send `MaxOutputTokens` and `Temperature` pointers when explicitly configured (non-zero)
- `ValidateImage` now uses `ErrEmptyImageData` sentinel instead of ad-hoc `errors.New`
- WebP validation now checks secondary WEBP magic at offset 8 (rejects WAV/AVI)
- Centralized errors in `pkg/errors/`, re-exported from `pkg/vision/` for backward compat
- `flake.nix` vendorHash updated to match current dependencies
- License metadata corrected to `unfree` (matching PROPRIETARY LICENSE file)
  > **Correction (retroactive, `[Unreleased]`):** the v0.2.0 tag shipped
  > `flake.nix` with `licenses.mit`, so this line was inaccurate as published.
  > The actual change to `licenses.unfree` landed in `[Unreleased]`. Recorded
  > here for honesty, not to rewrite history.
- README updated: removed non-existent Anthropic provider reference, added new error types, corrected license

### Removed

- Duplicate table-driven tests replaced by BDD suite (`screenshot_test.go`, `image_test.go`)
- Unused `AssertEq` and `AssertError` test helpers from `mock_test.go`

### Fixed

- Resolved all pre-existing golangci-lint failures so the release passes `golangci-lint run ./...` cleanly
- CLI image buffer built with `make(..., 0, n)` + `append` instead of a non-zero-length slice (makezero)
- WebP validation accepting any RIFF container (WAV, AVI) due to missing secondary magic check
- `Analyze`/`AnalyzeStream` sending `&0` for MaxOutputTokens/Temperature when not configured
- `ValidateImage` returning ad-hoc error instead of `ErrEmptyImageData`
- `AnalyzeStream` O(n^2) string concatenation for large responses
- `.gitignore` lines 31-36 missing `#` comment prefix
- `flake.nix` stale vendorHash causing `nix flake check` failure

## [0.1.0] - 2026-01-01

### Added

- Initial release
