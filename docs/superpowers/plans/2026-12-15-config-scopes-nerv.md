# Configuration scopes — nerv Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** nerv's `config.yaml` resolves through three layers (global, repository, local), every `nerv configure` write can target any of them, the wizard asks where to save, and the orchestrator and commands read one resolved view (`nerv config show --json`) instead of merging YAML by hand.

**Architecture:** nerv keeps its own comment-preserving write path (`configure.Set` → `finalizeMutation` → `configstore.Store`), which already formats list keys (`skills.*`, `critical_paths`) and validates the managed catalogue; a scope only changes which file that path writes. Reading goes through nerv-kit v0.2.0 `layered` (`Discover` for the repository and local paths, `Load` for the merge, `JSON` for the output, `EnsureIgnored` for the local file), with nerv's own global-path resolver kept because it protects fake test homes.

**Tech Stack:** Go 1.26, nerv-kit v0.2.0 (`layered`), existing `internal/configure`, `internal/wizard`, `internal/workflowconfig`, `internal/paths`.

**Spec:** `docs/superpowers/specs/2026-12-15-config-scopes-design.md` (delivery step 2).

## Global Constraints

- Layers, highest first: local `.ai-workflow/config.local.yaml`, repository `.ai-workflow/config.yaml`, global `paths.Resolve(home).UserConfig` (or `--config`).
- The global path is never taken from `layered.Discover`: the kit reads `%AppData%`/`$XDG_CONFIG_HOME` even for a fake home; nerv's `paths.Resolve` does not. Always overwrite `Paths.Global`.
- Rules for `config.yaml`: `Personal` is `workflowconfig.Personal{}.Has`; `RepoOnly` matches `enabled` and every path under `tasks`, `release` and `deploy` (keeps today's rule that the global file's tool sections never apply; they belong to `task.yaml`/`release.yaml`).
- An initialized repository is one whose repository file has a top-level `enabled: true` (the SessionStart hook's rule). `repo` and `local` scopes need it; otherwise exit 1 with `<root> is not initialized for NERV: run nerv configure --init-repo <root>`.
- The local file is written mode 0600, after `layered.EnsureIgnored`; the ignore line is `.ai-workflow/*.local.yaml*`.
- The scope prompt text is the kit's: `Save to: [g]lobal, [r]epository (shared), [l]ocal (only me) [g]: ` (only the allowed choices).
- `models:` writes (`--set-model`, the wizard's models section, `apply-models`) stay global; `--scope` with `--set-model` exits 2 with `--scope applies to --set only: models are saved globally`. Reading `models:` follows the layers (a repository `models:` block keeps working, as today).
- Previous-file refusals (`config.yml`, `.ai-workflow.yml`) run before any layered read or write.
- Tests never touch the real home, the real `%AppData%`, a real git or the network.
- Build with 0 warnings: `gofmt -l .` empty, `go vet ./...`, `go test ./...`, `bash tests/hook-session-start.test.sh` green.

## Review Focus

- A fake home in tests (`opts.Home` = temp dir) must never resolve the global file under the real `%AppData%`/`$XDG_CONFIG_HOME` — the `Paths.Global` override must hold in every entry point (`config show`, `configure --scope`, wizard).
- `--scope repo` in a repository whose file has `enabled: false` (or a nested `enabled: true`) must be refused, matching the hook.
- `--scope local --set skills.code=a,b` must write the same list formatting the global file gets, not the string `"a,b"`.
- A global `tasks.provider` (or any `tasks.*`/`release.*`/`deploy.*` key) must not appear in `config show` values; a repository one still does.
- `config show` outside a git repository prints the global layer only, exit 0.

---

### Task 1: Kit bump, rules, paths and the initialized check

**Files:**
- Modify: `go.mod`, `go.sum` (nerv-kit `v0.2.0`)
- Create: `internal/configure/scope.go`, `internal/configure/scope_test.go`

**Interfaces:**
- Produces:
  ```go
  // Rules is config.yaml's layered.Rules.
  func Rules() layered.Rules
  // LayeredPaths finds config.yaml's three files for cwd; Global is
  // configOverride or paths.Resolve(home).UserConfig, never the kit's.
  func LayeredPaths(ctx context.Context, r runner.Runner, home, configOverride, cwd string) (layered.Paths, error)
  // Initialized reports whether root's repository file has a top-level
  // `enabled: true`.
  func Initialized(root string) (bool, error)
  // ParseScope maps "global", "repo", "local" (and "" → Global).
  func ParseScope(s string) (layered.Layer, error)
  ```

- [ ] **Step 1: Failing tests** in `scope_test.go`: `TestRules_RepoOnly` (`enabled`, `tasks.provider`, `release.projects`, `deploy.targets` → true; `git.base_branch`, `models.coder` → false); `TestRules_Personal` (`tasks.providers.teamwork.assignee_id` → true, `git.base_branch` → false); `TestLayeredPaths_GlobalIsNervsResolver` (fake home, `t.Setenv("AppData", <other temp>)` and `t.Setenv("XDG_CONFIG_HOME", <other temp>)` → `Global == paths.Resolve(home).UserConfig`); `TestLayeredPaths_ConfigOverride`; `TestLayeredPaths_RepoAndLocal` (FakeRunner toplevel → `Repo`/`Local` under root); `TestInitialized` (top-level `enabled: true` → true; `enabled: false`, nested `x:\n  enabled: true`, missing file → false); `TestParseScope` (`bogus` → error naming the three values).
- [ ] **Step 2:** `go test ./internal/configure/ -run "TestRules|TestLayeredPaths|TestInitialized|TestParseScope"` → FAIL (undefined).
- [ ] **Step 3:** `go get github.com/war-apps/nerv-kit-by-gentle-ai@v0.2.0`; implement. `Initialized` uses `config.Parse(...).Scalar("enabled") == "true"` (top-level only, like the hook).
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5:** Commit `feat(configure): resolve config.yaml's global, repository and local files`.

### Task 2: `nerv config show --json`

**Files:**
- Create: `cmd/nerv/config_show.go`, `cmd/nerv/config_show_test.go`
- Modify: `cmd/nerv/main.go` (a `case "config":` routing `show`; not listed in `usage`)

**Interfaces:**
- Consumes: Task 1.
- Produces: `nerv config show [--json] [--cwd <dir>] [--config <path>]` — prints `Resolved.JSON()` (the flag is accepted for symmetry with the other tools; output is always JSON). Exit 0; 1 on a refusal or a read error (message on stderr); 2 on usage errors with a usage line `usage: nerv config show [--json] [--cwd <dir>] [--config <path>]`. `--cwd` defaults to the process working directory.

- [ ] **Step 1: Failing tests:** `TestConfigShow_MergesLayers` (global `git.base_branch: main` + `git.worktree: ask`, repo `enabled: true` + `git.base_branch: develop`, local `git.worktree: never` → values and `sources` `git.base_branch: repo`, `git.worktree: local`); `TestConfigShow_ToolSectionsFromGlobalIgnored` (global `tasks: {provider: teamwork}` → no `tasks` in values; same in repo → present); `TestConfigShow_PersonalInRepoWarns` (repo `tasks.providers.teamwork.assignee_id` → `warnings` has the kit message, value absent); `TestConfigShow_OutsideRepo` (runner exit 128 → global values, exit 0); `TestConfigShow_RefusesPreviousUserFile` (`config.yml` beside the user file → exit 1, stderr names `nerv migrate`); `TestConfigShow_UsageError` (`nerv config bogus` → exit 2).
- [ ] **Step 2:** `go test ./cmd/nerv/ -run TestConfigShow` → FAIL.
- [ ] **Step 3:** Implement: refusals (`paths.Resolve(home).RefusePreviousUser()`, and `paths.RefusePreviousProject(root)` inside a repository) → `LayeredPaths` → `layered.Load(p, Rules())` → `JSON()`.
- [ ] **Step 4:** `go test ./cmd/nerv/` → PASS.
- [ ] **Step 5:** Commit `feat(config): print the resolved configuration with nerv config show`.

### Task 3: `nerv configure --set --scope global|repo|local`

**Files:**
- Modify: `cmd/nerv/configure.go` (flags `--scope`, `--cwd`; usage text), `internal/configure/configure.go` (`Result.Scope`), `internal/configure/set.go` and/or `internal/configstore/store.go` (local file mode 0600), `cmd/nerv/configure_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces: `--scope` (default `global`) selects the file `configure.Set` writes by setting `Paths.Config` to `layered.Paths.Global`/`Repo`/`Local`; `Result` gains `Scope string` (`json:"scope"`), printed in the human output as `Saved to <path> (<scope>)`. `repo`/`local` outside an initialized repository → exit 1 with the Global Constraints message; `local` runs `layered.EnsureIgnored` first and writes 0600; a new local file starts with no header. `--set-model` with `--scope` → exit 2 (message in Global Constraints). `--print --scope repo|local` prints that file.

- [ ] **Step 1: Failing tests** (in `configure_test.go`, FakeRunner for git, temp repo with `enabled: true`): `TestConfigureSet_ScopeRepoWritesTheRepositoryFile` (comments in the repo file kept); `TestConfigureSet_ScopeLocalWritesAndIgnores` (`.gitignore` gains `.ai-workflow/*.local.yaml*`; file mode 0600 off Windows); `TestConfigureSet_ScopeLocalListKeyFormatting` (`skills.code=a,b` → same YAML the global write produces for the same input); `TestConfigureSet_ScopeRepoNeedsInitialized` (`enabled: false` → exit 1, exact message); `TestConfigureSet_DefaultScopeIsGlobal` (no `--scope` → user file, `scope: global` in `--json`); `TestConfigureSetModel_RefusesScope` (exit 2, exact message); `TestConfigureSet_BadScope` (exit 2).
- [ ] **Step 2:** `go test ./cmd/nerv/ -run "TestConfigureSet_|TestConfigureSetModel_RefusesScope"` → FAIL.
- [ ] **Step 3:** Implement; update `configureUsage` (`--scope global|repo|local`, `--cwd <dir>`) and the copy in `docs/commands.md`.
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5:** Commit `feat(configure): save a key to the global, repository or local file`.

### Task 4: The wizard asks where to save

**Files:**
- Modify: `internal/wizard/userconfig.go`, `internal/wizard/wizard.go` (`Options.Cwd`, the resolved `layered.Paths`), `internal/wizard/prompt.go` (a `scope` question over the session's scanner), `cmd/nerv/configure.go` and `cmd/nerv/install.go` (pass the cwd), `internal/wizard/wizard_test.go`

**Interfaces:**
- Consumes: Task 1, Task 3 (`Paths.Config` per scope).
- Produces: in an initialized repository the user-config section starts with the scope question (kit prompt text; `g`/`r`/`l` or the words; empty → global), then asks every field with the chosen file's current values and writes that file. Outside an initialized repository nothing changes (no question). The models section stays global.

The session reads with a `bufio.Scanner`; do not wrap the same input with the kit's `AskScope` (two buffers on one stream lose input). Reuse `layered.Allowed(initialized, false)` for the choices.

- [ ] **Step 1: Failing tests:** `TestWizard_AsksScopeInInitializedRepo` (answers `l` then the fields → the local file holds them, the global file untouched, prompt text exact); `TestWizard_NoScopeQuestionOutsideRepo` (existing answers sequence unchanged, output has no `Save to:`).
- [ ] **Step 2:** `go test ./internal/wizard/ -run Scope` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./...` → PASS (existing wizard and `--answers` tests unchanged: their cwd is not an initialized repository; if one is, give it an explicit non-repo cwd rather than changing its answers).
- [ ] **Step 5:** Commit `feat(wizard): ask whether to save globally, in the repository or locally`.

### Task 5: Prose reads `nerv config show --json`; commands offer the scope

**Files:**
- Modify: `plugin/skills/nerv-orchestrator/SKILL.md` (`## Configuration resolution` and the model-resolution and merge lines), `plugin/skills/nerv-orchestrator/references/phase-note.md`, `references/odd-document.md` (merged configuration wording), `plugin/commands/status.md` (sources from `config show`), `plugin/commands/configure.md` (ask the scope; apply with `--scope`), `plugin/commands/init.md` (step 2 reads `config show`; answers saved with `nerv configure --set ... --scope <choice>` after `--init-repo`)
- Modify: the prose tests that pin these files (`s11_user_config_prose_test.go`, `init_setup_prose_test.go`, `launch_label_prose_test.go`, `role_catalogue_prose_test.go`, and any other that fails) — keep every pinned behavior, change only strings this task rewrites
- Create: `config_scopes_prose_test.go` (root package): `SKILL.md`, `status.md`, `init.md` contain `nerv config show --json`; `configure.md` and `init.md` contain `--scope` and `config.local.yaml`; `SKILL.md` no longer contains `Resolve NERV configuration from exactly two files`.
- Modify: `docs/configuration.md` (three layers, local file, ignore line, `--scope`, `config show`, rules for `enabled` and tool sections), `docs/commands.md`, `README.md` ("Where files live")

- [ ] **Step 1:** Write `config_scopes_prose_test.go`; `go test . -run ConfigScopes` → FAIL.
- [ ] **Step 2:** Rewrite the prose and docs. The orchestrator keeps: `enabled` read only from the repository file; models resolved from the merged view; personal keys never from the repository file.
- [ ] **Step 3:** `go test ./...` → PASS.
- [ ] **Step 4:** Commit `docs(config): read the resolved configuration and offer the save scope`.

### Task 6: Full gate and record

**Files:**
- Create: `odd/tasks/config-scopes.md` (header, specs S1-S5 quoting the user's decisions from the design's Intent, tasks with routes and commits, log L1 = the user's request)

- [ ] **Step 1:** `gofmt -l .` (no output), `go vet ./...`, `go test -count=1 ./...`, `bash tests/hook-session-start.test.sh` → all green.
- [ ] **Step 2:** Manual check with the built binary on a scratch repository under `D:\projectsSync\.assets\temp\nerv-gentle-ai\2026-12-15\` (`git init`, `nerv configure --init-repo`, `--set --scope local`, `config show --json`), with `--config` pointing at a scratch global file so the real user config is not touched.
- [ ] **Step 3:** Commit `docs(odd): record configuration scopes for nerv`.

Deferred to later steps (not this plan): replacing `internal/config`'s YAML editor with the kit's `yamldoc` (needs `Remove` in the kit), the `defaults:` clean-up and the migration offers (step 5).
