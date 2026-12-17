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
| K1 | S2 | nerv-kit | inline | pending | |
| K2 | S6 | nerv-kit | inline | pending | |
| R1 | S3 | nerv-release | inline | pending | |
| R2 | S4, S7 | nerv-release | inline | pending | |
| N1 | S3 | nerv | inline | pending | |
| N2 | S5 | nerv | inline | pending | |
| N3 | S2 | nerv | inline | pending | |
| N4 | S8 | nerv | inline | pending | |

Route evidence: each item is small and the repositories depend on the kit release, so the work runs inline, one task after another.

## Log

- L1 (2026-12-17): "terminamos los pendientes".
- L2: Ruling (S6). `FoldDefaults` refuses a `defaults:` that is not a mapping, instead of reporting it: refusing needs no new exported action, so the kit stays a patch release (0.3.1), and callers already surface its errors as warnings.
- L3: Ruling (S3). `terminalText` is not moved to the kit. nerv-task and nerv-release already have their own copies, and moving it would force a nerv-task change and a kit minor release for a three-line helper. nerv-release moves its copy into an internal package that `legacymigrate` can use; nerv gets its own.
