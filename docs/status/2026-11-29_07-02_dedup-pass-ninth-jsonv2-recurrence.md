# Status: dedup pass + NINTH jsonv2 recurrence restored (2026-11-29 05:30 – 07:02)

Session window: 2026-11-29 ~05:20 CET to 07:02 CET. Trigger: owner said
"deduplicate". Outcome: **1 harmful clone extracted, baseline back to 3
accepted groups; a broken-on-master jsonv2 re-migration found, audited and
restored; docs updated.** HEAD at report time: `3d7ec4a`. Working tree:
clean (daemon committed everything in 5 commits: `d466b2c`, `13c7344`,
`04a2509`, `9bf2636`, `3d7ec4a`).

## SCOPE — what this report VERIFIED vs NOT

**Verified this session (exact command + date, all 2026-11-29):**

- `art-dupl --type-aware --sort total-tokens -t 5` → **0 actionable** (23
  detected, all suppressed)
- `art-dupl --type-aware --sort total-tokens -t 1` → 4 shown before the
  extraction, **3 shown after** — the remaining 3 match the accepted rows in
  `docs/DUPLICATION_POLICY.md` (art-dupl **v0.10.0**, up from the v0.7.x the
  old baseline cites)
- `go build ./...` → BUILD-OK; `go vet` on reviewd/visionreviewd/vision → clean
- `go test -count=1 ./internal/reviewd/ ./cmd/visionreviewd/ ./pkg/vision/`
  → all ok; both guard tests green
  (`-run TestNoJSONv2ImportsModuleWide`, `-run TestNoJSONv2`)
- `golangci-lint run ./internal/reviewd/` → **0 issues** (local
  **v2.15.0** — see §e-3, CI pins v2.14.0)
- `gofmt -l` over `internal/reviewd/ cmd/ pkg/` → clean
- tree-wide grep `encoding/json/v2|encoding/json/jsontext` (excluding guard
  tests + vendor) → clean, at working tree AND at HEAD (`git grep`)
- Full-diff audit of auto-commit `c6313c4` (all 16 files) before restoring

**NOT verified (and why):**

- **CI on the FIXED tree** — latest run `46223642058` is a FAILURE on
  `c6313c4` (the v2 commit); no run exists yet for `d466b2c`..`3d7ec4a`.
  Fix is locally verified; CI verdict pending.
- `go test -race` NOT run (plain test runs only); nix steps 7–9 of the
  verification matrix NOT run (scoped session: dedup + restore, no dep or
  build-config changes; deps unchanged so nix/vendorHash risk is nil, but
  the claim is not backed by a run).
- Which GOEXPERIMENT regime the local test runs used was not checked
  (shells normally inherit `GOEXPERIMENT=jsonv2`; the daemon package needs
  jsonv2 anyway, so both suites passing is expected under either regime for
  the SDK package).
- `GOEXPERIMENT=none` watchdog assertion not re-run (dependency set
  unchanged this session; 2026-11-28 proof stands).
- `--suggest-generics` window not re-scanned under v0.10.0 (old "6 shown,
  accepted" claim is a v0.7 artifact).
- The 23 `-t 5`-suppressed groups were trusted to the tool's classification
  + existing `// art-dupl:accept` markers, not hand-re-judged.
- Whether the daemon commits are pushed (I did not and will not push; no
  `git fetch` was run).

## a) FULLY DONE

1. **Dedup pass per the deduplicate-code skill.** Default `-t 5` scan: 0
   actionable. Canonical `-t 1` scan: 4 shown; one was NOT in the accepted
   table — the `config.go` 2-site duration-parse contract
   (`parseOptionalDuration` / `parseDurationField`, both wrapping
   `ErrInvalidConfig` with field + offending value, differing only in the
   empty-string short-circuit and the example hint). Judged HARMFUL (same
   domain rule, two places), extracted: `parseOptionalDuration` now
   delegates to `parseDurationField`; ONE parse-and-wrap site remains
   (`internal/reviewd/config.go:280`). No test pinned the message text;
   callers unchanged (6 call sites across `Config` parse, retry policy,
   health gate).
2. **NINTH jsonv2 recurrence: detected → audited → restored.** A stale-LSP
   depguard warning on `config.go:4` tripped the tree-grep ritual: 13 Go
   files across the module had been re-migrated to `encoding/json/v2` +
   `jsontext` by auto-commit `c6313c4` (2026-11-29 04:43, "16 changed
   files", "Daemon: true") — full pattern set: import swaps,
   `json.RawMessage`→`jsontext.Value`,
   `NewEncoder/Decoder`→`MarshalWrite/UnmarshalRead`, and the
   `omitempty`→`omitzero` wire flip AGAIN. CI run `46223642058` red on it.
   Full-diff audit first: every hunk in all 13 Go files was pure
   v2-migration pattern; the commit also carried 3 legitimate non-Go files
   (v0.8.0 release status doc, formatter rewrite of the 2026-11-28 status
   doc, `flake.lock`). Restored the 13 files byte-identical to
   `c6313c4~1` (= `c156f57`) via `git restore --source`; KEPT the 3
   non-Go files. Guards green after; HEAD clean of v2 imports.
3. **Re-applied the dedup edit on the restored v1 file** and re-verified
   (build/vet/fmt/lint/tests/guards/grep, listed in SCOPE).
4. **Docs updated** (memory-maintenance mandate):
   - `AGENTS.md`: NINTH recurrence appended to the jsonv2 bullet (with
     commit ids, pattern set, what was kept vs restored, detection story);
     Code-Duplication current-state line → **3 clone groups** at
     `-t 1`, v0.10.0, 2026-11-29, plus the new extraction.
   - `docs/DUPLICATION_POLICY.md`: new Current State paragraph (verified
     command + date + tool version), new helpers-table row
     (`parseDurationField` delegation).
5. **CI root-cause named**: the failing run `46223642058` is the v2
   re-migration, NOT the kaptinlin watchdog (that job stays red by design).

## b) PARTIALLY DONE

1. **The dedup iteration itself**: both required scans ran and the harmful
   group was eliminated — but the `-t 5`-suppressed 23 groups and the
   `--suggest-generics` window were not re-judged under v0.10.0 (see
   SCOPE). The old "everything below -t 1 accepted" claim is now v0.10-era
   only for the plain `-t 1` scan.
2. **The restore's verification**: complete on the local CLI side
   (build/vet/fmt/lint/tests/guards/grep), but the 9-step matrix subset was
   NOT completed (no `-race`, no nix steps) and CI has not re-run. This is
   a deliberate scoping decision for a no-deps-change session, but it means
   the "everything green" claim is local-only until CI agrees.
3. **Session-start ritual**: eventually executed (grep + guard test), but
   only MID-session when the LSP warning forced it — the ritual that would
   have caught `c6313c4` in minute one ran in minute ~30. The AGENTS.md
   LESSON ("after ANY auto-commit, run the tree-wide grep immediately")
   was applied reactively, not proactively.
4. **docs-health HARVEST**: this report's §f is input for TODO_LIST.md;
   not harvested this session (and the two prior reports' §f lists are
   still carried by hand — third session in a row).

## c) NOT STARTED (noticed this session, untouched)

1. CI job that runs both guard tests on EVERY push (the gap that let
   `c6313c4` sit red on master; release-doc §f-35 already asks for it).
2. Hunting the runner that invokes `jsonv1tov2` without `--config` — the
   `.go-auto-upgrade.json` exclusion failed to prevent the ninth
   recurrence, same as the eighth.
3. golangci-lint pin divergence: I ran local **2.15.0** while CI/docs pin
   **v2.14.0** — the exact 2026-09-07 lesson (version-divergent lint
   verdicts) in miniature.
4. AGENTS.md slimming: my ninth-recurrence append grew the already-huge
   jsonv2 bullet further, against the 220-line cap direction.
5. Stale `golangci_lint_ls` reseat: it served the stale depguard warning on
   `config.go` for the whole session despite a clean CLI (0 issues) — I
   treated CLI as truth (correct per house rule) and left the LSP stale.
6. Squash/annotate decision for `13c7344` — the daemon committed my
   intermediate mangled config.go state as its own commit before the fixup
   (`04a2509`); history noise, never cleaned.
7. CHANGELOG line for the ninth-recurrence restore (the daemon committed
   the fix without a changelog entry; CHANGELOG discipline was already a
   §e finding of the release report).
8. All carried backlog (file-size program, docs-gates red, live-journal
   audit, Dependabot #12, release runbook, …) — listed in §f.

## d) TOTALLY FUCKED UP (this session's own mistakes)

1. **Edited on top of a broken tree.** My first dedup edit to
   `config.go` landed on the v2-imported file. I had not run the
   session-start ritual (v2 grep + guard test + CI check) before editing;
   the restore then discarded that edit and I had to re-apply it. Cost:
   one wasted edit cycle + a mangled intermediate commit. The house lesson
   exists in writing; I applied it late.
2. **Botched edit sequence on config.go after the restore.** Two failed
   `edit` calls (stale mod-time guard), then a WRONG old_string/new_string
   pair that succeeded and DELETED the `// MarshalJSON …` comment + blank
   line instead of extracting the delegation — caught on the next `view`
   and repaired, but the daemon committed the broken intermediate as
   `13c7344` before my fixup landed as `04a2509`. Sloppy; should have
   viewed immediately after the restore and edited once, correctly.
3. **Blocked destructive restore.** First `git restore --source` ran
   without the `ALLOW_GIT_DESTRUCTIVE=1` prefix the house hook requires —
   predictable block, one wasted round trip. I knew the hook exists.
4. **Forgot to check CI at session start.** The art-dupl output told me
   CI was red (`gh run` hint baked into the tool's output); I only acted
   on it when the grep ritual ran ~30 minutes in. A 30-second
   `gh run list` up front would have re-ordered the whole session.
5. **Accepted `-t 5` "0 actionable" too easily at first.** The clean
   default-threshold scan alone would have ended the session as "done"
   with 4 accepted-but-undocumented groups at `-t 1` unexamined. The repo's
   own baseline convention (`-t 1`) saved it — that check happened only
   because the policy doc pins the canonical threshold.

## e) WHAT WE SHOULD IMPROVE

1. **Make the session-start ritual a hook, not a memory.** This is the
   second session in a row where a documented "run this at session start"
   rule (v2 grep, guard test) was applied late. A `session-reminders`-style
   PreToolUse hook or a buildflow preflight grep would remove the reliance
   on model discipline (release-doc §f-12/36 and §f-48 already propose
   this; the ninth recurrence is the fresh proof case).
2. **Guard tests in CI on every push** closes the detection gap for real:
   detection this time was LUCK (a stale LSP warning happened to name the
   exact import). The guards sat red ~70 minutes this time (vs 4 weeks for
   the eighth) only because a session happened to run.
3. **Lint version pin discipline**: run lint through the flake binary (or
   bump the CI pin to 2.15.0 in one commit) so local claims are
   CI-comparable. My "0 issues" claim today is from 2.15.0, CI pins
   2.14.0.
4. **Edit-after-restore hygiene**: after ANY external file mutation
   (restore, daemon, formatter), `view` the target region immediately
   before the next edit; never chain an edit from remembered content.
   This session's mangled edit came from exactly that chain.
5. **AGENTS.md jsonv2 bullet has become a saga** (nine recurrences inline,
   now ~1,300+ words). Move the recurrence history to `docs/DEPS.md`
   (single incident table: date, commit, files, pattern, restored-at) and
   leave a one-line pointer + the standing RULES in AGENTS.md. Every new
   recurrence currently makes the problem worse.
6. **`art-dupl:accept` markers for the 3 remaining accepted groups** (or a
   pinned-count gate): the policy doc argues acceptance should be a gate,
   not prose; today acceptance is prose only.
7. **The daemon commits intermediates.** A botched intermediate edit
   became `13c7344` seconds after I wrote it. Options: pause the daemon
   during incident work (analog of the release session's "tag the
   verified SHA" rule), or accept the noise and annotate. Needs an owner
   ruling (see §g-2).

## f) NEXT TASKS (up to 50, ordered: 🔥 urgent / 🟡 soon / 🟢 backlog)

Legend: [new] = noticed this session; [carried] = already in the 2026-11-28
report §f or the v0.8.0 release report §f — re-listed here because nothing
acted on them yet.

🔥 Urgent (correctness / unblock CI)

1. Confirm CI green on the fixed tree (`d466b2c`..`3d7ec4a`): the latest
   run is the FAILURE on `c6313c4`; re-run or wait for the daemon push and
   verify. [new]
2. Add a CI job running BOTH guard tests
   (`TestNoJSONv2ImportsModuleWide` + the pkg/vision one) on every push —
   converts luck-based detection into deterministic detection. [carried,
   sharpened]
3. Find the runner that invoked jsonv1tov2 without `--config` on 2026-11-29
   ~04:43 (check pma/buildflow session logs) and kill or configure it.
   Third recurrence with the exclusion in place. [carried, sharpened]
4. Move the v2 grep earlier: buildflow preflight or pre-commit check that
   greps `encoding/json/v2` (fail, not warn). [carried]
5. Live-journal audit: `visionreviewd doctor` + `backup` on ALL live data
   dirs; grep journals for `View:StreamMarker:` keys (fleet-untouched
   still unverified either way). [carried]
6. Close Dependabot PR #12 with a comment pointing at docs/DEPS.md and
   go-cqrs-lite#162. [carried]
7. golangci-lint pin alignment in ONE commit: bump CI action input +
   config-verify install + docs to 2.15.0, or pin local to the flake
   binary (2026-09-07 lesson; violated in spirit this session). [carried]
8. Read the full diffs of `13c7344` vs `04a2509` (the intermediate vs
   fixed config.go) and confirm the mangled state is fully superseded at
   HEAD (stat-shape check done; byte-level not). [new]
9. Re-run the negative-control on both guards (scratch v2 import → guard
   FAIL); last verified 2026-10-31. [carried]
10. CHANGELOG entry for the ninth-recurrence restore (daemon commits skip
    changelog discipline). [new]

🟡 Soon (docs / knowledge / hygiene)

11. Harvest ALL pending §f lists (2026-11-28 report, v0.8.0 release
    report, this report) into `TODO_LIST.md` via docs-health HARVEST —
    third session carried by hand. [carried, worsening]
12. Slim AGENTS.md toward the 220-line cap: move the jsonv2 recurrence
    saga + go-cqrs-lite pins narrative into `docs/DEPS.md` as an incident
    table; leave one-line pointers + standing rules. [carried, worsened]
13. Re-seat golangci_lint_ls (stale depguard warning all session) — or
    accept and document that LSP lint warnings are advisory-only here. [new]
14. Add `.Get()` vs `.String()` key/display note to DOMAIN_LANGUAGE.md's
    StreamID + Replay entries. [carried]
15. docs-gates: annotate / audit-all / cadence to green. [carried]
16. Refresh stale living docs flagged by doc-files-age-check (README
    ~1512h, FEATURES.md, TODO_LIST.md ~672h). [carried]
17. Record non-reachable advisories GO-2026-6278 (gorilla/websocket) +
    GO-2026-5932 (x/crypto openpgp) in docs/DEPS.md with accept/bump
    decisions. [carried]
18. Retry `pkg.go.dev/fetch/…@v0.8.0` until docs render. [carried]
19. Write the release runbook into docs/ (SHA-pinned tagging, `--latest`
    for 0.x, proxy check, dev-cycle reset, trash-not-rm). [carried]
20. Propagate v0.8.0 to consumers (SystemNix module input, website-fleet
    config pins). [carried]
21. README/FEATURES version badge + install lines; FEATURES DONE-stamps
    for 0.8.0 features; ROADMAP release-policy note. [carried]
22. CHANGELOG link references (`[Unreleased]: …/compare`) — add them. [carried]
23. Re-baseline `art-dupl --suggest-generics` under v0.10.0 (old "6 shown,
    accepted" is a v0.7 claim); consider `// art-dupl:accept` markers or a
    pinned-count gate for the 3 accepted groups (gate-not-prose). [new]
24. Sample-judge the `-t 5`-suppressed groups (23 this scan) once, so
    "suppressed" is trusted rather than assumed. [new]
25. `cqrs-lint . --fail-on-stale-suppressions`; remove stale directives. [carried]

🟢 Backlog (needs owner rulings / upstream movement / large refactors)

26. Full-lane BuildFlow gate policy decision (`.buildflow.yml` policy
    skips vs leave-red) — owner decision, still open. [carried]
27. File-size split program (22 files over cap: commands.go 799,
    vision.go 666, features_test.go 946 first). [carried]
28. Split pkg/vision/vision.go + cmd/vision/main.go + config.go per the
    prior §f items 30/32/33. [carried]
29. perf_test.go `b.N` → `b.Loop()` (4 gopls hints, flagged again this
    session in diagnostics). [carried]
30. io-surface: `commands.go` backup output temp+rename; document the two
    probe writes as ephemeral. [carried]
31. `nix flake update` triage (vulnix: 21 derivations with advisories). [carried]
32. Re-check `dep-drift` output matches the DEPS.md declined list after
    the pin-backs. [carried]
33. Add the per-module current-pin table to docs/DEPS.md. [carried]
34. Dependabot/buildflow exclusion for the go-cqrs-lite family until #162
    closes. [carried]
35. go-version-auto-configure policy: `go 1.27.4` patch component in the
    go.mod directive — keep for setup-go or move to a `toolchain` line. [carried]
36. Confirm `go mod vendor` + `vendorHash.nix` match go.mod on master
    (vendor-freshness/fod-hash-freshness preflight warnings). [carried]
37. Watch go-cqrs-lite#162; on a release keyed by `StreamKey()`: bump the
    family, re-bless the golden fixture per PROVENANCE, re-audit every
    `id.StreamID` call site. [carried]
38. Watch fantasy for a config switch on the post-step `ctx.Err()` abort
    (v0.46 semantics declined 2026-11-28). [carried]
39. Watch kaptinlin/jsonschema for a dual-regime release; when it ships:
    restore the full `GOEXPERIMENT=none` SDK-subset build (watchdog job
    flips green). [carried]
40. A2UI v1.0 upgrade when it leaves candidate status. [carried]
41. go-cqrs-lite v5 migration (ROADMAP) after #162 closes. [carried]
42. `nix run .#release-check` app wrapping the 9-step verification matrix. [carried]
43. Session-start rituals checklist in crush-config (v2 grep + guard tests
    + CI status; this session is the proof case). [carried, sharpened]
44. Decide daemon behavior during incident work: pause vs commit-intermediates
    (see §e-7, §g-2). [new]
45. lychee: `https://a2ui.org/specification/v0_9_1/` 404 in docs/A2UI.md +
    README — find the moved URL or pin the working link. [carried]
46. shellcheck warning on scripts/shoot-sites.sh:83 (fleet-critical,
    touch carefully). [carried]
47. vulture unused vars (cdp-shoot.py `doc_h`, fleet-404-audit.py `st`);
    bandit B108 /tmp paths in fleet scripts → tempfile or curated skips. [carried]
48. gomod-checker: vendor-directory ignore directive in go.mod. [carried]
49. cue-vet ci.yml shape complaint ("jobs.actionlint: 2 errors in empty
    disjunction") — verify against fleet CI policy; file upstream if the
    schema is wrong. [carried]
50. binary-check flagging the deliberate golden-journal fixture → curated
    skip (tied to the BuildFlow §g-2 ruling). [carried]

## g) QUESTIONS I CANNOT ANSWER MYSELF

1. **Which runner/harness invoked jsonv1tov2 without `--config` at
   2026-11-29 ~04:43?** I cannot see other sessions' logs or crons; the
   exclusion config is proven necessary-not-sufficient, so naming the
   runner decides between "fix the invocation" vs "kill it and rely on the
   CI guard job". If you don't know either, should I just build the CI
   guard job and stop hunting?
2. **Should the daemon be paused during incident/restoration work, and do
   you care about the intermediate-commit noise?** This session's botched
   intermediate edit became commit `13c7344` seconds after I wrote it (fixup
   `04a2509` right after). Options: pause daemon during incidents (like the
   release session's tag-the-verified-SHA rule), squash annotated, or
   accept the stream as-is.
3. **Do you want the AGENTS.md slimming pass (jsonv2 saga + go-cqrs-lite
   pins → docs/DEPS.md incident tables, pointers left behind) as the
   immediate next task?** My ninth-recurrence append grew the longest
   bullet further; every future recurrence makes it worse. A yes means a
   focused docs-health-style pass next session.

---

_Scope discipline note: per owner instruction this report covers ONLY this
session's work (dedup pass + ninth jsonv2 recurrence) and what it
incidentally noticed. §f "carried" items are re-listings from the two prior
reports read during the `c6313c4` audit, not new research._
