# Configuration clean-up: follow-ups

Objective: close the items `odd/tasks/config-cleanup.md` deferred (I3, M1-M5), then release nerv. Each of nerv-kit, nerv-release and nerv has a branch `feature/config-cleanup-followups` off `develop`.
Runner: `go vet ./...` and `go test ./...` in each repository, plus nerv's hook suite. Delivery: one PR per repository to develop, then releases (kit 0.3.1, nerv-release 3.0.1, nerv). Every push, merge and release waits for the user's yes.

## Specs

- S1. Request (2026-12-17): "terminamos los pendientes". The pending items are listed in `odd/tasks/config-cleanup.md` L13 and L15.
- S2. I3: "set `cmd.WaitDelay` (e.g. 500ms) in the kit's `ExecRunner`. Look each tool path up once and reuse it." Context: on Windows, killing git's launcher leaves its grandchild holding nerv's pipe, so the 3s `migrate-notice` bound does not hold.
- S3. M1: "Repository values still reach the terminal raw": nerv `internal/migrate/taskyaml.go` `renderValue(existing)`; nerv-release `legacymigrate` warnings (registry host, environment names). "Fix: share one `terminalText` ... and use it in `Render` and in those warnings."
- S4. M2: "In nerv-release, the personal-key and fold gates use plans computed before the legacy conversion ... Fix: recompute after `applyMigration`."
- S5. M3: "`migrate.go:335` prints 'nerv migrate: nothing to migrate' and then may go on to run tool migrations. Fix: print that line only when no tool migration is pending."
- S6. M4: "`FoldDefaults` (kit) silently deletes a `defaults:` value that is not a mapping ... Fix: report it, or refuse."
- S7. M5: "A failure part-way through `nerv-release migrate` leaves earlier steps written ... the output should say which steps finished."
- S8. nerv's release, whose CHANGELOG names the nerv-release version that has `migrate --skip-personal` (3.0.0).

## Tasks

| ID | Specs | Repo | Route | Status | Commit |
|----|-------|------|-------|--------|--------|
| K1 | S2 | nerv-kit | inline | done | afeca28 |
| K2 | S6 | nerv-kit | inline | done | 8f7d359 |
| R1 | S3 | nerv-release | inline | done | 60482eb |
| R2 | S4, S7 | nerv-release | inline | done | b1de08a |
| N1 | S3 | nerv | inline | done | b161ca6 |
| N2 | S5 | nerv | inline | done | 165bd94 |
| N3 | S2 | nerv | inline | done | 891b5b0 |
| N4 | S8 | nerv | inline | done | f42b016, v8.2.0 |

Route evidence: each item is small and the repositories depend on the kit release, so the work runs inline, one task after another.

## Log

- L1 (2026-12-17): "terminamos los pendientes".
- L2: Ruling (S6). `FoldDefaults` refuses a `defaults:` that is not a mapping, instead of reporting it: refusing needs no new exported action, so the kit stays a patch release (0.3.1), and callers already surface its errors as warnings.
- L3: Ruling (S3). `terminalText` is not moved to the kit. nerv-task and nerv-release already have their own copies, and moving it would force a nerv-task change and a kit minor release for a three-line helper. nerv-release moves its copy into an internal package that `legacymigrate` can use; nerv gets its own.
- L4: Done, each with RED watched, then GREEN and the full suite passing (kit go test ./...; nerv-release go test ./...; nerv go test ./... plus the hook suite, 23 passed and 1 skipped):
  - K1 afeca28: `ExecRunner` sets `WaitDelay` 500ms. The test re-runs the test binary as a parent holding a grandchild: without the fix, Run blocked 10s past a 300ms deadline.
  - K2 8f7d359: `FoldDefaults` refuses a scalar or list `defaults:` and leaves the file unchanged; an empty `defaults:` is still removed.
  - R1 60482eb: `internal/termtext` (moved from cmd); the conversion's notes and warnings are quoted when they hold control characters.
  - R2 b1de08a: Finding (S4): the fold ran after the conversion, so `defaults.deploy.providers.ssh-compose.infisical_project_id` was folded up under its old name and deploy refused it. The global file is now converted again after a fold. The personal plan is recomputed after the conversion. A failing later step names the steps already written ("already written: the conversion of the legacy sections"). The input-closed errors say what they left undone instead of "nothing written".
  - N1 b161ca6: nerv's plan notes and warnings are quoted (own `terminalText`, L3).
  - N2 165bd94: with nothing of its own and a tool pending, nerv migrate prints "nothing of its own to write"; the tools' checks run once.
  - N3 891b5b0: `lookUpTools` runs once per command (notice, migrate, doctor cached, install offer): one `version` run per tool instead of two.
  - N4 f42b016: the CHANGELOG, docs/commands.md and the usage text name nerv-release 3.0.0 or later.
  - Next, each waiting for the user's yes: kit PR and release 0.3.1; bump the kit in nerv-release and nerv (K1 only takes effect there through the kit); nerv-release PR and release 3.0.1; nerv PR and release.
- L5 (2026-12-17): Delivered. Each step ran after the user's yes.
  - nerv-kit v0.3.1: PR #16, release #17 (annotated tag on its merge commit), back-merge #18. Windows CI first failed on #16: the test's orphaned grandchild held runner.test.exe, so `go test` could not delete it. The test now kills the grandchild by the pid the parent prints (ed54c95); RED rechecked against the old runner.
  - nerv-kit 0.3.1 bumped in nerv-release (9ef3413) and nerv (0d02d29; nerv was still on 0.2.0).
  - nerv-release v3.0.1: PR #27, release #28, back-merge #29.
  - nerv v8.2.0: PR #224, release #225, back-merge #226 (opened by the workflow).
    - Ruling: `maintainer-release apply` would leave the hand-written notes under `[Unreleased]`, so the section was cut by hand, as 8.1.0 was. The guard passed.
    - The notes were missing the configuration scopes and the gentle-ai update notice, which were already on develop. They were added, and the repository personal-key change is listed under Changed.
  - The merged branches were deleted locally and on origin.

