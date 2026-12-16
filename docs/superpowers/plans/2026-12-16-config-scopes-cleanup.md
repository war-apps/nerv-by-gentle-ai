# Configuration scopes, step 5: clean-up offers — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Old configuration left by earlier versions is cleaned up on offer, never silently: the global `defaults:` seed becomes the top level, repository personal keys move to the local file, and install, upgrade and the session start offer it.

**Architecture:** The two migrations every tool needs (fold the global `defaults:`, move repository personal keys to the local file) move from nerv-task's `internal/migrate` into nerv-kit's `layered` package, released as kit v0.3.0. nerv-task, nerv-release and nerv call them with their own `layered.Rules`. nerv's `migrate --user` stops writing `defaults:`; a hidden `nerv migrate-notice` in the SessionStart hook tells the session to offer `nerv migrate` when the repository has something to clean up.

**Tech Stack:** Go 1.x, gopkg.in/yaml.v3, nerv-kit (`layered`, `atomicfile`, `runner`), bash (SessionStart hook).

**Spec:** `D:\projectsSync\.future\nerv-gentle-ai\docs\superpowers\specs\2026-12-15-config-scopes-design.md` (sections "Clean-up (always offered)" and "Delivery order" item 5).

## Global Constraints

- "la migracion se debe ofrecer": nothing is written without the user's yes at a terminal; a non-terminal run prints a hint naming the command, except `nerv-task migrate` / `nerv-release migrate` run by hand, which keep their documented non-terminal behavior.
- Every global-file write keeps a `<file>.bak-migrate-<ts>` backup; repository files are covered by git (nerv-task's existing rule) or `.nerv/backups/` where the tool already uses it.
- A repository file never supplies a personal key (anti-goal: "A committed repository file that can redirect anyone's SSH, Infisical, Teamwork assignee or any other personal key.").
- Tests never touch the real home or `%AppData%\ai-workflow\*.yaml`: set `APPDATA`, `XDG_CONFIG_HOME`, `HOME` and `USERPROFILE` to a temp dir, or inject the path.
- No network in tests; git is faked through `runner` or run in a temp repository.
- Each repository ships on its own `feature/config-cleanup` branch off `develop` and its own PR with `--base develop` (nerv-task's default branch is `main`).
- Semantic commits, no AI attribution; artifacts in English.

## Decisions (builder calls, made here)

1. **Shared code goes to the kit** (alternative rejected: copy nerv-task's ~250 lines into nerv-release and nerv — three copies of a security-relevant rule). Cost: one more repository and a kit tag.
2. **A personal key inside a list item** (`deploy.targets[].config.ssh_key_file`) is removed from the repository file and reported with the command that sets it (`nerv-release configure --scope local --set ssh-compose.<key>=<value>`), never copied: the local layer replaces a list whole, so a copied item would hide the repository's targets.
3. **`nerv migrate` (repository mode) runs the installed tools' repository migrations** after its own, as it already runs `nerv-release migrate --user`: the SessionStart notice names one command.
4. **Detection for the notice and `doctor`** is one function; the tools are asked through `nerv-task migrate --dry-run --json` and a new `nerv-release migrate --dry-run --json`, each with a 3-second timeout; any failure counts as "nothing to report".
5. **`init`'s seeding from `defaults:` stays** (it only matters for a global file not yet migrated) and the loaders keep ignoring `defaults:`.
6. **nerv-release's Infisical install offer becomes the global migration offer** and its default turns from `[Y/n]` to `[y/N]`, the design's prompt.

## Review Focus

1. A global file whose `defaults:` and top level disagree on a nested mapping key (not a scalar): the fold asks per leaf and never drops the other leaves of the mapping.
2. A repository personal key whose value is a mapping or a list (`deploy.servers`): copied whole to the local file, and the local file's existing value is never overwritten without the user's yes.
3. The SessionStart hook in a repository where `nerv-task` or `nerv-release` hangs: the notice gives up within its timeout and the session still starts.
4. `nerv migrate --user` with nerv-task installed but nerv-release not: `tasks:` moves, `release:`/`deploy:` stay in the user config and are reported, and `defaults:` is not created.
5. A tracked or symlinked local file: every repository migration refuses before writing (reuse `checkLocalUntracked` / `layered` guards).

---

## Part A — nerv-kit (`D:\projectsSync\.future\nerv-kit-by-gentle-ai`)

### Task A1: `layered.FoldDefaults`

**Files:**
- Create: `layered/migrate.go`, `layered/migrate_test.go`
- Modify: `README.md` (package line), `CHANGELOG.md`

**Interfaces:**
- Produces:
  - `type MigrateAction string` with `DropDuplicate`, `KeepTopLevel`, `UseDefaults`, `CopyToLocal`, `Drop`, `Report`.
  - `type MigrateChange struct { Key, Value string; Action MigrateAction }`
  - `type MigrateReport struct { Changes []MigrateChange; Backup string }`
  - `func FoldDefaults(path string, now time.Time, dryRun bool, ask func(key, top, def string) (bool, error)) (MigrateReport, error)` — nerv-task's `migrate.User` moved as is (`ask` nil keeps the top level).

- [ ] **Step 1:** Move nerv-task's `internal/migrate` User tests into `layered/migrate_test.go`, renamed `TestFoldDefaults_*`; keep their assertions (output file, backup suffix `.bak-migrate-`, mode 0600, report actions).
- [ ] **Step 2:** `go test ./layered/ -run FoldDefaults` → FAIL (undefined).
- [ ] **Step 3:** Move `User`, `fold`, `load`, `encode`, `lookup`, `put`, `remove`, `index`, `text`, `collect` into `layered/migrate.go`, unexported except `FoldDefaults`.
- [ ] **Step 4:** Add `TestFoldDefaults_NestedMappingAsksPerLeaf` (Review Focus 1): top `a: {x: 1, y: 2}`, defaults `a: {x: 9, z: 3}`, ask returns false → result `a: {x: 1, y: 2, z: 3}`, one `KeepTopLevel` for `a.x`.
- [ ] **Step 5:** `go test ./layered/` → PASS. Commit `feat(layered): fold a global defaults: seed into the top level`.

### Task A2: `layered.MovePersonal`

**Files:**
- Modify: `layered/migrate.go`, `layered/migrate_test.go`, `CHANGELOG.md`

**Interfaces:**
- Consumes: A1's types; `Rules`, `Paths`, `EnsureIgnored`.
- Produces: `func MovePersonal(ctx context.Context, r runner.Runner, p Paths, rules Rules, now time.Time, dryRun bool, confirm func(key, value string) (bool, error)) (MigrateReport, error)` — nerv-task's `migrate.Repo` with the personal predicate taken from `rules` instead of manifests. A personal path containing `[]` is removed and reported with Action `Report`, never copied. `confirm` nil drops (Action `Drop`). Refuses an uninitialized repository with `ErrNotInitialized` (moved from nerv-task) and a tracked or symlinked local file.

- [ ] **Step 1:** Move nerv-task's Repo tests, renamed `TestMovePersonal_*`, building `Rules` directly.
- [ ] **Step 2:** Add `TestMovePersonal_ListItemKeyIsReportedNotCopied` (Decision 2): repo `deploy.targets: [{config: {ssh_key_file: /k}}]` with rule `deploy.targets[].config.ssh_key_file` → repo file loses the key, no local file, one `Report` change for `deploy.targets[].config.ssh_key_file`.
- [ ] **Step 3:** Add `TestMovePersonal_MappingValueCopiedWhole` and `TestMovePersonal_ExistingLocalValueKeptOnNo` (Review Focus 2).
- [ ] **Step 4:** Add `TestMovePersonal_RefusesTrackedLocal` (Review Focus 5).
- [ ] **Step 5:** Run → FAIL; implement; `go test ./...` → PASS. Commit `feat(layered): move repository personal keys to the local file`.
- [ ] **Step 6:** PR to `develop`; after merge, `chore(release): 0.3.0` per the kit's release flow (tag only on the user's yes).

## Part B — nerv-task (`D:\projectsSync\.future\nerv-task-by-gentle-ai`)

### Task B1: use the kit

**Files:** `go.mod`, `internal/migrate/migrate.go`, `internal/migrate/migrate_test.go`, `cmd/nerv-task/migrate.go`

- [ ] **Step 1:** Bump nerv-kit to v0.3.0. `migrate.User` → `layered.FoldDefaults`; `migrate.Repo` → `layered.MovePersonal(ctx, r, p, config.Rules(manifests), …)`; delete the moved code and tests (they live in the kit now). Keep `cmd/nerv-task/migrate.go`'s prompts and `--json` output byte-identical.
- [ ] **Step 2:** `go test ./...` → PASS; differential check of `nerv-task migrate --dry-run --json` and `--user --dry-run --json` on a scratch repo against the base binary: identical stdout, stderr, exit code. Commit `refactor(migrate): use the kit's layered migrations`.

### Task B2: install offers the global migration

**Files:** `cmd/nerv-task/install.go`, `cmd/nerv-task/install_test.go`, `README.md`, `CHANGELOG.md`

**Interfaces:** Produces `func offerGlobalMigration(path string, stdout io.Writer, opts cliOptions)`; called in `runInstallWithOptions` before `offerConfigure` (so the wizard reads the folded file).

- [ ] **Step 1:** Tests: `TestInstall_OffersGlobalMigrationOnATerminal` (global with `defaults:`; input `y` → file folded, backup exists, stdout has `Fold the defaults: of <path> into its top level? [y/N]: `); `…_NoKeepsTheFile`; `…_NoTerminalPrintsTheHint` (stdout has `run nerv-task migrate --user`); `…_NothingToFoldSaysNothing`. Previous-behavior test: `offerConfigure`'s prompt still follows.
- [ ] **Step 2:** Run → FAIL. Implement: `layered.FoldDefaults(path, now, true, nil)`; no changes → return; else terminal `[y/N]` then `FoldDefaults(path, now, false, ask)` with the existing per-key ask; else the hint `<path> still has a defaults: block: run nerv-task migrate --user --dry-run, then nerv-task migrate --user`.
- [ ] **Step 3:** `go test ./...` → PASS. Docs: install section of `README.md`, `CHANGELOG.md`. Commit `feat(install): offer to fold the global defaults: block`.

## Part C — nerv-release (`D:\projectsSync\.future\nerv-release-by-gentle-ai`)

### Task C1: `migrate --user` folds `defaults:`

**Files:** `go.mod`, `cmd/nerv-release/migrate.go`, `cmd/nerv-release/migrate_test.go`

- [ ] **Step 1:** Tests: `TestMigrateUser_FoldsDefaults` (global `defaults: {deploy: {git: {remote: up}}}` → top level `deploy.git.remote: up`, no `defaults:`); `TestMigrateUser_FoldAsksOnConflict` (terminal, prompt `defaults.%s is %s, the top level has %s: keep [t]op-level or use [d]efaults? [t]: ` as nerv-task); `TestMigrateUser_DryRunFoldsNothing`. Previous-behavior test: the old Infisical keys still move in the same run.
- [ ] **Step 2:** Run → FAIL. Implement: after `applyMigration` of the legacy plan, `layered.FoldDefaults(o.UserPath, now, dryRun, ask)` and print its changes in the plan's note style.
- [ ] **Step 3:** PASS. Commit `feat(migrate): fold the global defaults: block into the top level`.

### Task C2: repository personal keys move to `release.local.yaml`

**Files:** `cmd/nerv-release/migrate.go`, `cmd/nerv-release/migrate_test.go`

- [ ] **Step 1:** Tests: `TestMigrateRepo_CopiesPersonalKeyOnYes` (`deploy.providers.ssh-compose.ssh_key_file` and `deploy.servers` → `release.local.yaml`, repo file without them, `.gitignore` has `.ai-workflow/*.local.yaml*`); `…_NonTerminalDrops`; `TestMigrateRepo_TargetItemKeyReported` (stdout names `nerv-release configure --scope local --set ssh-compose.ssh_key_file=<value>`); `…_UninitializedSkips`.
- [ ] **Step 2:** Run → FAIL. Implement after the legacy conversion: `layered.MovePersonal(ctx, r, paths, workflowconfig.Rules(personal, targets), now, dryRun, confirm)` with prompt `%s is personal and the repository sets it to %s: copy it to your release.local.yaml? [y/N]: `.
- [ ] **Step 3:** PASS. Commit `feat(migrate): move repository personal keys to release.local.yaml`.

### Task C3: `migrate --json`, install offer, docs

**Files:** `cmd/nerv-release/migrate.go`, `cmd/nerv-release/install.go`, `cmd/nerv-release/install_optional.go`, tests, `README.md`, `docs/release-commands.md`, `CHANGELOG.md`

**Interfaces:** `--json` prints `{"pending": <bool>, "changes": <n>, "notes": [...], "warnings": [...]}`; `offerGlobalMigration(path string, stdout io.Writer, opts options) error` replaces `offerInfisicalMigration`.

- [ ] **Step 1:** Tests: `TestMigrate_JSONReportsPending`; `TestInstall_OffersGlobalMigration` (old Infisical keys or `defaults:` → `Migrate <path> now? [y/N]: `; empty answer keeps the file — Decision 6); `TestInstall_NoTerminalHint` (`run nerv-release migrate --user`).
- [ ] **Step 2:** Run → FAIL; implement; PASS. Docs and CHANGELOG (note the default change). Commit `feat(install): offer the global migration`.

## Part D — nerv (`D:\projectsSync\.future\nerv-gentle-ai`)

### Task D1: `migrate --user` stops writing `defaults:`

**Files:** `internal/migrate/defaults.go` (delete `moveUserDefaults`, `appendDefaults`), `internal/migrate/migrate.go`, `internal/migrate/taskyaml.go`, `internal/migrate/releaseyaml.go`, their tests, `cmd/nerv/migrate.go` (usage text)

- [ ] **Step 1:** Tests: `TestUser_SectionsMoveToToolTopLevel` (user `tasks.provider: teamwork`, `defaults.release.channel: beta` with both tools → global `task.yaml` top-level `provider: teamwork`, global `release.yaml` top-level `release.channel: beta`, user config without `defaults:`); `TestUser_ToolNotInstalledLeavesSection` (Review Focus 4: report `release:, deploy: kept: nerv-release is not installed`); `TestUser_DefaultsConflictKeepsTopLevel`. Update the existing tests that expected `defaults.<section>` in the user config.
- [ ] **Step 2:** Run → FAIL. Implement: drop `moveUserDefaults`; `moveUserTaskYAML` and `moveUserReleaseYAML` write `defaults.<section>` leaves to the tool file's top level (dstPrefix `""` / `<section>`), a top-level conflict kept and reported; remove an emptied `defaults:`.
- [ ] **Step 3:** PASS. Commit `fix(migrate): move user sections to the tools' top level, not defaults:`.

### Task D2: repository mode — local file and the tools' migrations

**Files:** `go.mod`, `internal/migrate/repo.go`, `cmd/nerv/migrate.go`, `cmd/nerv/ecosystem.go`, tests

- [ ] **Step 1:** Tests: `TestMigrateRepo_PersonalKeyToConfigLocal` (repo `config.yaml` personal key → `config.local.yaml` on yes); `TestMigrateRepo_RunsToolMigrations` (fake runner: `nerv-task migrate --dry-run --json --cwd <top>` pending → `nerv-task migrate --cwd <top>` run with stdin passed through; same for nerv-release; a tool not installed is skipped).
- [ ] **Step 2:** Run → FAIL. Implement with `layered.MovePersonal` and nerv's `workflowconfig.Rules`. PASS. Commit `feat(migrate): move repository personal keys to config.local.yaml and run the tools' migrations`.

### Task D3: the SessionStart notice and doctor

**Files:** `cmd/nerv/migrate_notice.go` (new), `cmd/nerv/main.go`, `cmd/nerv/doctor.go`, `plugin/hooks/nerv-session-start.sh`, tests

**Interfaces:** `func repoCleanupPending(ctx context.Context, opts options, top string) []string` — the names of what is pending (`config.yaml`, `task.yaml`, `release.yaml`), nil on any error (Decision 4). Hidden `nerv migrate-notice` prints, when non-empty: `This repository's configuration needs a clean-up (<names>): offer the user nerv migrate, which shows every step before writing.` and always exits 0.

- [ ] **Step 1:** Tests: `TestMigrateNotice_PrintsWhenPending`; `TestMigrateNotice_SilentWhenClean`; `TestMigrateNotice_SilentOnToolTimeout` (Review Focus 3: fake runner blocks past 3s → no output, exit 0); `TestDoctor_MigrationNamesToolFiles`; a hook test (bash) that the line appears after the update notice and the hook exits 0 when `nerv` fails.
- [ ] **Step 2:** Run → FAIL; implement; PASS. Hook: `nerv migrate-notice 2>/dev/null || true` after `update-notice`.
- [ ] **Step 3:** Docs: `docs/` command reference for `migrate` and the hook, orchestrator prose that tells the session how to offer it, `CHANGELOG.md`. Commit `feat(hooks): offer nerv migrate when the repository needs a clean-up`.

## Delivery

Kit PR → tag v0.3.0 (user's yes) → nerv-task PR → nerv-release PR → nerv PR; each repository's ODD document `odd/tasks/config-cleanup.md` tracks its part. Every push and merge waits for the user's yes.
