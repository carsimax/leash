# test-speed: make the Go test suite fast enough for day-to-day development

Branch `perf/test-speed` off `main` `5dcc8e9c` (leash is Claude Code only after odd/tasks/claude-only.md).
Delivery: work-unit commits on this branch; push and PR are separate user decisions.

## Specs

- S1 (L1, L2) Reduce wall-clock time of `go test ./...` (root module) and of `internal/cli` in particular, measured before/after each task with the same command on the same machine: "son muy tardadas y hacen que el desarrollo sea muy tardado"; "necesitamos una fase de optimizar".
- S2 Coverage is preserved: no test is deleted, skipped by default, or weakened to gain speed; every assertion keeps checking the same observable behavior. Moving a check to a slower tier requires an explicit user decision logged here.
- S3 No flakiness introduced: tasks that add `t.Parallel()` or shared fixtures pass `go test -count=3` (and `-race` on the touched package when feasible) on the touched packages.
- S4 Pre-existing baseline failures (claude-only L5) stay the only failures.

## Tasks

- [x] T0 Measure baseline (route: parent) — see L4 — commit: n/a
- [ ] T1 S1-S4 sharded test runner: `scripts/test.sh` compiles each heavy package's test binary once and runs it as N parallel processes over a balanced split of its top-level tests (internal/cli, internal/reviewtransaction), plus plain `go test` for the rest; same pass/fail semantics and exit code as `go test ./...`; documented in CONTRIBUTING.md (route: writer mx4pbvlt-i-ktns) — wall 682.9 s → 189.7 s / 188.5 s (two runs), same failures as baseline (claude-only L5), 1453 cli tests listed both ways, failure propagation shown on scratch module, bash 3.2 ok — commit: see git log (test: add sharded parallel test runner)
- [x] T2 S1-S3 build the CLI binary once per test process (route: writer mx4pm9c1-j-a2zg) — internal/testsupport.Build (sync.Once keyed by root/pkg/GOOS/GOARCH/flags/env), used by cli, update, legacyassets; other sites have a single caller or build something else; gain ~1-2 s (builds were already cached); -count=3 ok — commit: see git log (test: build test binaries once per process)
- [x] T3 S1-S3 fixed waits in reviewtransaction (route: writer mx4puw3f-k-04so) — maintenanceLockTimeout/storeResetLockTimeout const→var (same 2 s default) shortened to 200 ms in 3 serial tests; git_timeout contention test 2.1 s→~1.1 s; ~21 s of fixed waits removed; 10 s/24 h sleeps are killed helpers (not real waits); -count=3 and -race ok — commit: see git log (test: shorten fixed waits in review transaction tests)
- [ ] T4 S1-S3 shared git repo template for cli review tests (reuse reviewtransaction snapshotRepoTemplateOnce pattern) (route: writer) — commit:
- [ ] T5 CI uses the fast runner (item 5, own commit, needs user OK before push) (route: writer) — commit:

## Log

- L1 2026-12-01 user (verbatim): > bien ahora quiero que trabajemos en la optimizacion de los test actualemnte son muy tarsadas y hacen que el desarrollo sea muy tardado
- L2 2026-12-01 user (verbatim): > Defirivamebtw necesitamos un fase de optimizar
- L3 2026-12-01 explore map (task mx4ow3zu-h-unzz): internal/cli ~480 tests, 26 t.Parallel, ~180 t.Setenv/os.Setenv and 65 Chdir (serial); ~8 CLI binary builds without sync.Once (app_test.go:731, review_escalated_committed_scope_test.go:16, review_rejected_disposition_test.go:87, update/cooldown_concurrency_test.go:211, app/tty_boundary_test.go:238, gga/runtime_test.go:466, legacyassets/sdd_agent_digests_test.go:75,140); per-test git init in cli (runReviewCLIGit ~20 sites) while reviewtransaction already has snapshotRepoTemplateOnce (snapshot_test.go:23); fixed sleeps 2-10 s (reviewtransaction/git_timeout_test.go:60,104,107, target_status_test.go:1178); assets/formatter_ordering_test.go:290 runs `go test -list` in a test; CI runs plain `go test ./...`.
- L4 2026-12-01 baseline on 10-core Mac, `go clean -testcache && go test -json ./...`: wall 682.9 s (user 422.8 s, sys 430.1 s). Wall is set by internal/cli alone: package 681.5 s, sum of its 1452 top-level tests 641 s, i.e. it runs almost fully serially (767 tests <0.1 s, 337 <0.5 s, 164 <1 s, 158 <3 s, 26 ≥3 s; 184 tests ≥1 s account for 431 s). Next: internal/reviewtransaction 255.8 s (796 tests, sum 242 s), internal/app 39 s, e2e/organicruntime 26 s, internal/update 15 s; everything else <10 s and already runs concurrently. CPU floor ≈ (user+sys)/10 cores ≈ 85 s. Decision: process-level sharding of cli and reviewtransaction first (T1) because ~250 Setenv/Chdir uses and package-level test stubs make in-package t.Parallel risky; each shard process keeps its own env, cwd and globals. Raw data: /tmp/leash-perf/run.json.
- L5 2026-12-01 T1 result: cli shards 137-188 s (unbalanced round-robin), reviewtransaction shards 62-141 s; internal/app 130 s and e2e/organicruntime 69 s when run alongside the shards (CPU oversubscription, 10 shards on 10 cores). New critical path = slowest cli shard; next wins: timing-balanced shards, fewer subprocess/build costs (T2-T4).
- L6 2026-12-01 T2+T3 validated with two `scripts/test.sh -count=1` runs: 196.9 s and 210.6 s, only claude-only L5 failures, no flakes. No wall gain because the slowest internal/cli shard is the critical path. cli time is spread over review_* files (top: review_boundary_advancement 33 s/6 tests, review_selector_transition 33 s/12, review_last_event_closure 25 s/17, review_start_contract 20 s/22, review_committed_correction_pinned_base 20 s/1, review_lens_context 19 s/24); high sys time (430 s) points at subprocess (git) spawning; GIT_TRACE2 is stripped by test env isolation, so per-test git counts need another method.
