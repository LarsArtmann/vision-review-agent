# Status: cqrs-lint gate rescue + dependency-regression triage (2026-11-28)

Session window: 2026-11-28 ~12:50–19:20 CET. Trigger: `buildflow -s
cqrs-lint --format finding` exited 69 (18 findings, 1 error: F032).
Headline: the gate findings were mostly noise, but investigating them
surfaced **two real dependency regressions** and the **8th jsonv2
recurrence** — all fixed and verified. Final state: `buildflow -s
cqrs-lint` **exit 0, zero findings** (2026-11-28, run
`20261128-175616-c36a4867` and re-run at ~19:18).

Verification-claim norm honored: every claim below carries the command
and date it ran.

---

## a) FULLY DONE

1. **cqrs-lint gate green.** `buildflow -s cqrs-lint --format finding`
   → `"findings": []`, exit 0 (2026-11-28, twice). 12 findings carry
   inline `//cqrs-lint:ignore(...)` directives with dated reasons; zero
   stale-suppression warnings under `cqrs-lint .` (2026-11-28).
2. **8th jsonv2 recurrence reverted.** 15 files (reviewd
   `config.go`/`discover.go`/`health.go`, a2ui `component.go`/
   `messages.go`, 10 test files) had been re-migrated to
   `encoding/json/v2`/`jsontext` by the auto-daemon across commits
   `5f6cbbe` (2026-10-31 22:04) and `93999c3` (2026-11-28). All diffs
   audited hunk-by-hunk (pure v2-migration pattern, no legitimate
   change lost), then restored byte-identical to the `5f6cbbe~1` state
   via `git restore --source=5f6cbbe~1`. Guards green:
   `go test ./internal/reviewd/ -run TestNoJSONv2` +
   `go test ./pkg/vision/ -run TestNoJSONv2` (2026-11-28). Key finding
   recorded: the `.go-auto-upgrade.json` exclusion did NOT stop it —
   it is necessary-not-sufficient; the guard tests are the only
   reliable backstop and sat red/unrun for ~4 weeks.
3. **go-cqrs-lite family pin-back (journal-corruption regression).**
   Root-caused at source level: id v4.7.1 added `Name()` to
   `StreamMarker`, so `StreamID.String()` renders
   `StreamMarker:<value>`, and storage/bbolt's `eventKey`/`streamPrefix`
   format `%s` on `ref.ID` → display form leaks into journal keys →
   pre-bump journals unreadable through the store Load path
   (`LoadView` silently returned the initial state — the golden
   fixture proves it: 7 raw rows present, LoadView empty). Pinned back
   via `go get ...@v4.6.2` downgrades to the 2026-10-31 verified set
   (decider v4.7.1, event v4.13.0, id v4.6.2, storage/bbolt v4.2.2,
   go-branded-id v0.7.0, go-codec v0.3.2). Consumer-side forward-safe
   fixes: `.Get()` for keys/comparisons/parsing at
   internal/reviewd/replay.go:56,235 and the INDEX sort;
   `TestViewStreamID` now pins the `.Get()` key form.
4. **fantasy pin-back (ctx-abort behavior change).** v0.46.0 added a
   post-step `ctx.Err()` abort ("stop a canceled run rather than
   looping back" — verified in the v0.45.2↔v0.46.0 agent.go diff),
   which fails an in-flight review whose model call completed —
   contradicting the pinned contract
   (`TestPassContextCancelledMidPassSkipsRemainingViews`). A/B-proven
   in a scratch copy (v0.45.2 pass, v0.46.0 fail). Pinned to v0.45.2;
   `go.mod` carries `charm.land/fantasy v0.45.2` + catwalk v0.52.86.
5. **Go 1.27.4 toolchain bump.** GO-2026-6859 (reachable net/http
   MaxBytesReader race; symbol traces through reviewd + vision) is
   fixed only in 1.27.4. `go.mod` directive → 1.27.4 (locked nixpkgs
   already shipped go_1_27 = 1.27.4, verified via
   `nix eval github:NixOS/nixpkgs/58d0d3e9…#go_1_27.version`);
   GOTOOLCHAIN auto-switched locally. govulncheck:
   `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` →
   **"No vulnerabilities found / 0 reachable"** (2026-11-28, exit 0).
6. **Upstream defect filed with full evidence:**
   LarsArtmann/go-cqrs-lite#162 ("storage/bbolt: eventKey formats %s on
   StreamRef.ID — branded display form leaks into journal keys since
   id/v4.7.1"), draft at
   `go-cqrs-lite/docs/drafts/2026-11-28_bbolt-display-form-keys.body.md`,
   voice-checker passed (0 FAIL/0 WARN), filing verified landed
   (`gh issue view 162`). All gates of verify-before-filing passed
   (source-verified at pinned v4.2.3 AND upstream HEAD; empirical
   fixture repro; no duplicate issue found).
7. **Fleet scripts lint debt cleared.** 15 pre-existing ruff errors in
   `scripts/{cdp-shoot,fleet-404-audit,fleet-audit,hero-copy-audit}.py`
   resolved (reasoned `# noqa: BLE001` on deliberate catch-alls,
   `contextlib.suppress` teardown, shebang, `check=False`,
   set-comprehension). `ruff check scripts/` → "All checks passed";
   `python3 -m py_compile` green on all four (2026-11-28). This
   un-broke the `ruff-check-fix:repair` step (was the one FAILED step
   in `buildflow format`).
8. **Full verification matrix (2026-11-28, Go 1.27.4, jsonv2 regime):**
   `go build ./...`, `go vet ./...`, `gofmt -l .` clean;
   `go test ./...` green (full suite, background run + explicit
   re-runs); `go test -race ./internal/reviewd/ ./pkg/vision/` green;
   `GOEXPERIMENT=none go build ./pkg/errors/` fails with exactly the
   documented kaptinlin chain (watchdog shape unchanged);
   `go mod verify` all modules verified, `go mod tidy -diff` empty;
   `go mod vendor` synced (clears the preflight vendor-freshness
   warn); `golangci-lint run ./internal/reviewd/... ./cmd/visionreviewd/...`
   → 0 issues (local binary 2.15.0 — see §e/§f for the pin question);
   `nix run .#update-vendor-hash` OK;
   `nix flake check` → "all checks passed!" (includes visionreviewd
   build + version smoke, 2026-11-28).
9. **Memory updated (AGENTS.md).** go-cqrs-lite pins bullet rewritten
   (current pins + WHY DECLINED + `.Get()` rule + revisit trigger +
   fantasy decline + golden-gate credit); strong-ID bullet's
   "INDEX ordering sorts by `.String()`" corrected to `.Get()`;
   EIGHTH jsonv2 recurrence recorded; toolchain bullet updated to
   1.27.4 with provenance; new bullet documents the expected-red
   BuildFlow full-lane state. docs/DEPS.md gained the dated
   "Bump decline: id v4.7.x display-form keys + fantasy v0.46 ctx
   abort (2026-11-28)" section with revisit triggers.
10. **BuildFlow format lane step-clean.** After the ruff fixes:
    `buildflow format` → "v2 results: 70 success, 0 failed"
    (2026-11-28, /tmp/bf-format2.log). The remaining exit 69 is the
    findings gate on pre-existing policy findings (see §e) — no step
    fails anymore.

## b) PARTIALLY DONE

1. **F032 (catalog wiring)** — suppressed with a dated reason
   (internal/reviewd/replay.go event/v4 import), not wired. Genuinely
   blocked: EVERY importable catalog/v4 release (v4.13.0 → v4.15.1)
   requires id ≥ v4.7.4 (verified against each tag's catalog/v4/go.mod),
   which MVS-raises the whole family onto the journal-breaking keys.
   Unblocks when go-cqrs-lite#162 closes.
2. **Production-journal exposure audit** — NOT started beyond repo
   scope (see §c-1). The regression window is real: go.sum/vendor
   drifted ~2026-11-14 (vendor/modules.txt mtime) and the bump landed
   in go.mod on ~2026-11-28 morning; any daemon binary built from the
   bumped tree in that window would fork journals on write.
3. **AGENTS.md size debt** — grew further this session (bullet edits);
   the go-structure-linter/preflight cap is 220 lines (currently 403+).
   Recorded as owner decision; no diet executed.
4. **TODO_LIST.md harvest** — the follow-up tasks in §f live in this
   report only; TODO_LIST.md was not updated (docs-health pass would
   harvest them).
5. **CI state of today's auto-commits** — not checked (`gh run list`).
   All 10 required checks should run on push; the changed-tree checks
   I ran locally cover build/test/lint/jsonv2-compat/nix, but the
   remote job statuses are unverified as of this writing.
6. **Pinned golangci-lint (v2.14.0) run** — local lint used the
   2.15.0 binary on PATH (0 issues). The flake's pinned `nix run
   .#lint` (which matches CI per decision D4) was not executed this
   session; `nix flake check` does not run the lint app.
7. **govulncheck residual findings** — 2 uncalled findings ("1 in
   packages you import, 1 in modules you require") accepted as
   triaged-not-gates per the matrix, but NOT identified by name this
   session. Triage without naming is half triage.

## c) NOT STARTED

1. **Production journal health check** — run `visionreviewd doctor` +
   `visionreviewd backup` against the live data dirs
   (`~/.local/state/visionreviewd` / `~/.config/visionreviewd/websites.json`
   fleet) and grep journal keys for the `StreamMarker:` form. If any
   journal was written by a bumped-family binary, keys are
   display-form and the stream is forked → needs a one-time migration
   or a re-bless. This is the highest-uncertainty item of the session.
2. **Root-fix for the jsonv1tov2 migrator** — `.go-auto-upgrade.json`
   is proven insufficient. Options not started: find WHICH runner
   invoked the migrator without `--config` (session-driven tool, no
   unit), or move the guard to a scheduled/always-on surface.
3. **File-size refactor program** — 22 files exceed the fleet
   350-line cap (commands.go 799, features_test.go 946, vision.go 666,
   …). Not started; multi-session effort; needs an owner ruling on
   skip-vs-split first (see §g-2).
4. **`.buildflow.yml` policy decisions** — repo has NO .buildflow.yml;
   every fleet-policy conflict (file-size, docs-gates, binary-check,
   cue-vet, library-policy) currently surfaces as gate errors with no
   curated skip-with-rationale layer.
5. **DOMAIN_LANGUAGE.md StreamID nuance** — the `.Get()` (key form) vs
   `.String()` (display form) distinction is recorded in AGENTS.md but
   the glossary's StreamID entry does not carry it.

## d) TOTALLY FUCKED UP (honest list)

1. **Nothing shipped broken** — final state is fully verified green on
   every lane I touched. But four process failures happened:
2. **The jsonv2 imports sat in the tree for ~4 weeks** (5f6cbbe,
   2026-10-31 22:04 → today). The documented ritual is "after ANY
   auto-commit, run the tree-wide grep immediately" — I only ran it
   when the LSP surfaced depguard warnings mid-session (lucky), though
   to be fair the session STARTED from an auto-commit HEAD
   (`93999c3`, "Daemon: true") where the ritual applied from minute
   one. Cost: a week of red CI nobody looked at.
3. **The go.mod downgrade dance**: I first hand-edited the require
   lines, `go mod tidy` MVS-ratcheted id back up (indirects), wasted a
   cycle; `go get @older` downgrades (which resolve a consistent list)
   worked first try. Should have been the first move.
4. **The scratch probe test** (`internal/reviewd/scratch_probe_test.go`)
   failed inside the full suite run once (open-handle lock artifact)
   before I deleted it — avoidable noise in a green-run claim.
5. **Full-lane findings-gate surprises**: two `buildflow format` runs
   (≈1.5 min each) failed on things outside the session's task (ruff
   — fixed on sight; the remaining ~28 pre-existing policy errors —
   documented, not fixed). The second failure consumed time discovering
   a state the owner may already know.
6. **I never verified whether a production daemon ran on the broken
   binaries** (see §c-1) — the repo is green but the FLEET impact is
   unproven either way. This is the one open question that could turn
   "regression prevented" into "regression already bit us".

## e) WHAT WE SHOULD IMPROVE

1. **Session-start ritual**: any session touching a repo with
   auto-commit daemons should run the tree-wide jsonv2 grep + guard
   tests BEFORE the first task, not reactively. (Cheap: ~15 s.)
2. **Dependency downgrades**: reach for `go get mod@version` (MVS-aware
   resolution) directly; hand-editing require lines loses to transitive
   ratchets.
3. **Guard visibility**: guard tests that only fail when someone runs
   `go test` are the weak link (CI was red 4 weeks unnoticed). The
   guard needs a surface someone actually watches (buildflow preflight
   check, dashboard, or commit-time hook).
4. **Findings-gate triage norm**: distinguishing "pre-existing
   fleet-policy tension" from "this session's regression" early (one
   `git stash` + re-run baseline would have attributed findings
   instantly).
5. **Suppression hygiene**: run `cqrs-lint --fail-on-stale-suppressions`
   when adding directives, so dead suppressions can't accumulate.
6. **Bump provenance**: dep bumps landed without the verification
   matrix running (vendor freshness + golden gate caught it a session
   later). The revisit-trigger pattern works, but the trigger should
   be checkable by tooling (e.g., DEPS.md sections keyed to
   `go list -m` output), not memory.
7. **This report's own gap**: verification claims must embed command +
   date — several older claims in AGENTS.md still cite 2026-10-31
   runs; the matrix should be re-run in full after the pin churn of
   today (steps 1–9; steps 1–6 done today, step 7's `nix run .#test`/
   `.#lint` and step 8's explicit `nix build` ran only via flake check
   + update-vendor-hash).

## f) NEXT TASKS (up to 50, ordered: 🔥 urgent / 🟡 soon / 🟢 backlog)

🔥 Production & correctness
1. Run `visionreviewd doctor` + `visionreviewd backup` on ALL live
   data dirs (websites fleet + project journals); verify no
   `View:StreamMarker:` keys exist (session §c-1).
2. If §f-1 finds display-form keys: migrate (rewrite keys bare-form)
   or restore from the last known-good backup; re-bless nothing until
   upstream #162 closes.
3. Verify CI on master post-session (`gh run list --repo
   LarsArtmann/vision-review-agent --limit 5`): all 10 required checks
   expected green (local lanes all green today).
4. Run the full 9-step verification matrix once on the final tree
   (steps 7–9 explicitly: `nix run .#test`, `nix run .#lint` with the
   PINNED golangci, `nix build .` + `nix build .#visionreviewd`).
5. Run `cqrs-lint . --fail-on-stale-suppressions` to certify the 12
   new directives are all live.
6. Identify by name the 2 residual govulncheck findings ("import" +
   "require" level) and record verdicts in DEPS.md.
7. Investigate the `vulnix go-1.27.3` derivation sighting — which
   attr still pulls go 1.27.3 after the 1.27.4 lock (bootstrap?).
8. Chase `nix-checker stale-hash-lock-drift` (go.mod mtime >
   vendorHash write): either refresh vendorHash.nix write or confirm
   the checker's heuristic is mtime-only noise (update-vendor-hash
   already verified OK today).
9. Watch go-cqrs-lite#162; on upstream fix: bump family, re-bless the
   golden fixture per PROVENANCE recipe, re-audit StreamID call sites,
   THEN wire F032.
10. Watch fantasy releases for a statement on the v0.46 cancel
    semantics; owner decision to adopt or stay (DEPS.md entry exists).

🔥 jsonv2 guard hardening
11. Find the runner that invoked jsonv1tov2 without `--config`
    (check pma/buildflow session logs, 2026-10-31 22:04 + 2026-11-28
    windows) and fix the invocation.
12. Evaluate moving the guard earlier: pre-commit or buildflow
    preflight check that greps `encoding/json/v2` (fail, not warn).
13. Negative-control the guards again after today's restore (scratch
    v2 import → guard FAIL) — last verified 2026-10-31.
14. Decide the long-term json/v1 stance: the kaptinlin blocker is
    unchanged; re-verify the `GOEXPERIMENT=none` watchdog shape after
    every dep change (done today, shape intact).

🟡 Docs & knowledge
15. Harvest §f items into TODO_LIST.md (docs-health pass).
16. Shrink AGENTS.md toward the 220-line cap: move per-incident
    narratives (json recurrences, bump declines) into docs/DEPS.md +
    docs/status/, leave one-line pointers.
17. Add the `.Get()` vs `.String()` key/display distinction to
    DOMAIN_LANGUAGE.md's StreamID + Replay entries.
18. Re-run `docs-gates annotate/audit-all/cadence` after the harvest
    to turn the 3 docs-gates errors green.
19. Refresh stale living docs flagged by doc-files-age-check:
    README.md (1512h), FEATURES.md, TODO_LIST.md (672h each).
20. Fix the md-go-validator warning on the archived
    2026-08-12 catwalk status doc (go code block syntax).
21. Record in AGENTS.md that buildflow `library-policy` advises
    `encoding/json/v2` — the exact forbidden import — so no session
    ever "fixes" that advice.
22. Write the DEPS.md upstream-watch entry for #162 (add to the
    upstream watch table alongside the kaptinlin one).

🟡 Dependency & tooling hygiene
23. golangci-lint pin decision: docs/CI say v2.14.0 (decision D4),
    local PATH serves 2.15.0 — either bump the pin fleet-wide in one
    commit (CI input + config-verify install + docs) or pin local to
    the flake binary. Never let them diverge again (the 2026-09-07
    lesson).
24. Run `nix run .#verify-bump` once over today's pin changes as the
    formal bump gate (build/vet/fmt/lint/race/tidy-diff/verify).
25. `nix flake update` triage: vulnix reports 21 derivations with
    advisories (binutils, glibc, perl criticals, zlib critical) — a
    channel bump would refresh most; schedule it.
26. Re-check `dep-drift` (`nix run .#dep-drift`) after the pin-backs:
    it will flag the deliberately-pinned go-cqrs-lite family + fantasy
    as behind latest — confirm the advisory output matches DEPS.md's
    declined list (expected drift, documented).
27. Add the per-module current-pin table to DEPS.md (single source of
    truth for D005-style doc freshness).
28. Consider a dependabot/buildflow exclusion for the go-cqrs-lite
    family until #162 closes, so no future auto-bump re-breaks it.

🟡 Code health (file-size program — needs §g-2 ruling first)
29. Split cmd/visionreviewd/commands.go (799 lines) by subcommand.
30. Split pkg/vision/vision.go (666) — withPrepared core vs Analyze
    variants vs Agent construction.
31. Split pkg/vision/a2ui/component.go (525) and messages.go (480).
32. Split cmd/vision/main.go (568) — flags/config vs listing vs advice.
33. Split internal/reviewd/config.go (623).
34. Test files over cap (features_test 946, preprocess_test 679,
    golden_journal_test 613, main_test 850, fakeserver_test 457,
    structured_test 425, config_test 472, store_test 364,
    conformance_test 397, model_test 435, reviewer_test 356) — split
    by concern or get a per-project cap override.
35. replay.go (358) + store.go (403) + pipeline.go (359) + model.go
    (403) — today's suppressions pushed two of these just over 350;
    split or override.
36. Modernize perf_test.go b.N loops to b.Loop() (4 gopls hints,
    2026-11-28).
37. io-surface infos: commands.go:403 + commands.go:744 +
    blobstore.go:41 probe writes are non-atomic — write to temp +
    rename, or document probe-only intent.

🟢 Backlog / watch
38. Re-run `cqrs-lint scorecard` after #162 closes to see adoption
    coverage with catalog wired.
39. lychee broken links: `https://a2ui.org/specification/v0_9_1/`
    404s in docs/A2UI.md + README.md:39 — find the moved URL or
    pin the working spec link.
40. shellcheck warning on scripts/shoot-sites.sh:83 — one-off fix
    (capture script; touch carefully, fleet-critical).
41. vulture 60%-confidence unused vars: cdp-shoot.py doc_h,
    fleet-404-audit.py st — drop or use.
42. bandit B108 hardcoded /tmp paths in fleet scripts — these are
    run-artifacts per policy; either route through tempfile or add
    per-file bandit skips in a curated config.
43. `gomod-checker`: vendor directory not ignored in go.mod
    (info) — add the ignore directive or document why not.
44. cue-vet ci.yml shape complaint ("jobs.actionlint: 2 errors in
    empty disjunction") — verify against the fleet CI policy spec;
    file upstream if the cue schema is wrong (CI itself is green).
45. binary-check flagging `internal/reviewd/testdata/golden-journal.bbolt`
    — deliberate fixture; needs a curated skip (tied to §g-2).
46. After #162: re-run the M14 perf baseline (replay µs/event) to
    confirm no drift from the eventual family bump.
47. Keep an eye on kaptinlin dual-regime release (existing watchdog
    job does this — just don't ignore it when it flips red to green).
48. Consider a fleet-wide "session-start rituals" checklist in
    crush-config (jsonv2 grep, guard tests, git log scan) — this
    session's lesson generalizes.
49. Evaluate cqrs-lint's `--fail-on=warning` for a future strict mode
    once warnings are dispositioned (today: 0 findings anyway).
50. Celebrate: the golden-journal gate did exactly its job — a silent
    state-loss regression died in a test, not in a production journal
    (pending §f-1 confirming the fleet was untouched).

## g) QUESTIONS I CANNOT ANSWER MYSELF

1. **Did a visionreviewd binary built from the broken dependency
   window (id ≥ v4.7.1, i.e. anything built after ~Nov 14 vendoring)
   actually RUN against your live journals** (websites fleet at
   `~/.config/visionreviewd/websites.json`, project journals under
   the configured data dirs)? I can audit the journals' keys myself —
   but only if you point me at the live data dirs and confirm no
   daemon is mid-pass (bbolt single-writer). If one ran, the affected
   journals have `View:StreamMarker:` keys and silently forked.
2. **Full-lane gate policy**: for the ~28 pre-existing error findings
   (350-line cap over 22 core files, docs-gates backlog, the
   deliberate golden binary, cue-vet's CI shape) — do you want a
   curated `.buildflow.yml` with skips-with-rationale (gate goes
   green, findings tracked as debt), or a committed file-splitting
   refactor program (gate stays red until done), or leave the full
   lane red as-is and keep judging per-step?
3. **F032 endgame shape**: when go-cqrs-lite#162 closes and catalog/v4
   becomes adoptable — do you want full catalog docs (a
   `visionreviewd catalog` subcommand exporting AsyncAPI/D2/EventCatalog
   to a directory), or the lighter declared-truth form (a Builder
   wired in a drift-pinning test only)? The rule accepts either; the
   deliverable shape is your call.

---

*Session commits: auto-daemon committed continuously ("Daemon: true");
final HEAD at report time: `dd5a767`. Nothing was pushed manually; no
remote operations were performed.*
