# Configuration scopes: global, repository and local

Date: 2026-12-15. Status: design, approved approach A.
Repositories: nerv-kit-by-gentle-ai (first), nerv-gentle-ai, nerv-task-by-gentle-ai, nerv-release-by-gentle-ai.

## Intent

The user wants to configure one repository "a little differently" from the
global configuration, for each of the three files: nerv's `config.yaml`,
nerv-task's `task.yaml` and nerv-release's `release.yaml`. That includes
personal keys (for example another Infisical project or another SSH key for
one repository). Old configuration left behind by earlier versions must be
cleaned up, and that clean-up is **offered**, never done silently.

Original request (Project 2 of the Infisical work): "un selector de alcance
global/repo para toda configuración, y limpieza general de configuraciones
viejas"; "la configuración puede ser global o de repo, donde la de repo
pisa la global". Decisions in this conversation: "hagamos lo de los archivos
.local, que el cli lo agregue al gitignore"; "la migracion se debe ofrecer".

## Today (the problem)

- Every `configure` (nerv, nerv-task, nerv-release) writes the global file
  only. The repository file is written only by `init` (which rebuilds it
  wholesale) or by slash commands that hand-edit YAML.
- "Repository overrides global" means three different things: nerv merges
  key by key; nerv-task ignores every global key in a repository that has a
  `task.yaml` (`provider` included); nerv-release never applies global
  non-personal keys at run time, and a repository that sets a personal key
  is an error.
- In nerv-task and nerv-release the global file reaches a repository only
  through the `defaults:` block, which seeds `init` and never applies.
- nerv-task has no Go loader: the model reads and merges the YAML from
  prose (`plugin/task/skills/task/SKILL.md`). The nerv orchestrator also
  merges `config.yaml` from prose.
- Old-shape clean-up exists only as specific `migrate` steps; no install,
  upgrade or session offers a repository migration (nerv only reports it in
  `doctor`).

## Goals

1. **One layering model for all three files.** Three layers, resolved key
   by key, highest first:
   1. local: `.ai-workflow/<tool>.local.yaml` (only on this machine),
   2. repository: `.ai-workflow/<tool>.yaml` (committed),
   3. global: `<UserConfigDir>/ai-workflow/<tool>.yaml`,
   then the built-in default. `<tool>` is `config`, `task` or `release`.
2. **The global file applies at run time** as the base of every repository
   (not only as a seed).
3. **Personal keys** (the keys each tool marks `scope: user`, plus nerv's
   frozen `Personal` list) are read from the local and global layers only.
   The repository layer never supplies one.
4. **Every configuration flow asks where to save**: global, this repository
   (shared) or this repository (only me). The two repository choices appear
   only in an initialized repository; "this repository (shared)" is not
   offered for a personal key.
5. **The CLI keeps the local file out of git**: when it creates a local file
   it adds `.ai-workflow/*.local.yaml*` to the repository's `.gitignore`
   (the trailing `*` covers the backups `Save` takes, which hold the
   previous personal values). Personal-key rules match paths in lower
   case, and the repository file refuses a key under a personal mapping
   too. *(Kit final review, 2026-12-15.)*
6. **Old configuration is cleaned up on offer**, with a backup, for both the
   global file and the repository files.

## Non-goals

- Model assignment (`models:` and `nerv apply-models`): it writes
  `~/.claude` agents, which are machine-wide; it stays global-only.
- Unsetting a global key from a repository (an explicit "null" override).
- Changing what each provider declares as `scope: user` or `scope: repo`.
- Removing a semantic-release configuration after `nerv-release setup
  --import` (it belongs to the user's project).
- Making `init` merge into an existing repository file (today it rebuilds
  it with a backup); unchanged.

## Anti-goals (failure even if it works)

- A committed repository file that can redirect anyone's SSH, Infisical,
  Teamwork assignee or any other personal key.
- A migration that edits a committed file, or the global file, without the
  user saying yes.
- The model merging YAML layers by hand in prose after this ships.
- A local file that ends up committed because the ignore rule was missing.
- NERV turning on in every repository because of a global key.

## Approaches

- **A. Shared resolver in nerv-kit (chosen).** One package loads the three
  layers, merges them and enforces the personal-key rule from a table each
  tool passes in; it also owns the save-scope prompt and the `.gitignore`
  helper. Each CLI exposes the resolved result as JSON and every skill or
  command reads that instead of the YAML. Costs more up front (four
  repositories), but the rule lives in one tested place.
- **B. Each tool merges on its own, prose taught the rule.** Faster to
  start; leaves three implementations plus the model merging by eye, which
  is how the three meanings of "repository overrides global" came about.
- **C. Generate a merged "effective" file on disk.** Rejected: a third file
  that drifts out of date.

## Decided design

### nerv-kit: package `layered` (name is the builder's call)

- `Load(paths Paths, personal func(keyPath []string) bool) (Resolved, error)`
  reads global, repository and local (each optional), and merges them.
- **Merge rule:** mappings merge recursively key by key; a scalar or a list
  in a higher layer replaces the lower one whole (a repository's
  `deploy.targets` list replaces the global list, it is not appended).
- **Personal rule:** a personal key found in the repository layer is never
  applied. Loading succeeds and reports a warning naming the file, the key
  and the fix: "<key> is personal and is ignored in <file>: move it to
  .ai-workflow/<tool>.local.yaml or your global <tool>.yaml (nerv migrate
  offers this)". Same in the three tools; nerv-release's current hard error
  becomes this warning (never applying the key is what keeps it safe, and
  existing repositories keep working until they migrate). *(Builder-check
  call.)*
- **Personal keys inside lists** are named with a `[]` path segment (for
  example `deploy.targets[].config.ssh_key`); the predicate receives that
  form. Lists still replace whole. *(Builder-check call.)*
- **Local layer in worktrees:** the local file is untracked, so a task
  worktree has none. The resolver reads `.ai-workflow/<tool>.local.yaml`
  from the current worktree and, when it is absent there, from the main
  worktree (`git rev-parse --git-common-dir`), so personal overrides follow
  the user into worktrees. *(Builder-check call.)*
- **Sources:** `Resolved` records, for every leaf, which layer supplied it.
- **Save:** `Save(scope Scope, keyPath, value)` with `Scope` one of
  `Global`, `Repo`, `Local`; comment-preserving (reuse the `config.Document`
  YAML editing that nerv and nerv-release already duplicate, moved into the
  kit); refuses a personal key with `Repo`. Writing `Local` ensures the
  ignore rule first.
- **Ignore helper:** `EnsureIgnored(repoRoot)` appends the line
  `.ai-workflow/*.local.yaml*` to `<repoRoot>/.gitignore` (creating the
  file) unless `git check-ignore` already ignores both
  `.ai-workflow/x.local.yaml` and a backup of it; idempotent; reports when
  it changed the file.
- **Prompt helper:** asks
  `Save to: [g]lobal, [r]epository (shared), [l]ocal (only me) [g]: `
  — shows only the choices allowed for the key and the repository state;
  non-terminal runs default to global unless `--scope` is given. When the
  run's scope is "repo" and a personal key comes up, the wizard asks for
  that key only: `[l]ocal (only me) or [g]lobal [l]`. `--scope repo --set`
  on a personal key exits 2 naming `--scope local`. *(Builder-check call.)*

### Each CLI

- `configure --set k=v --scope global|repo|local` (default global). The
  wizard asks the save scope once per run (and again only for a personal
  key when the chosen scope was "repo").
- `config show --json [--cwd <dir>]`: prints
  `{"values": {...merged...}, "sources": {"a.b.c": "local|repo|global|default"}}`.
  Hidden from short help, documented in the command docs. Values of keys
  whose last segment contains `password`, `token` or `secret` print as
  `"<redacted>"`: the output lands in the model's transcript. Plugins ship
  embedded in each binary and `install` lays them down together, so the
  prose needs no fallback for a binary without `config show`.
  *(Builder-check calls.)*
- "Initialized repository" keeps each tool's meaning: nerv — the repository
  `config.yaml` has `enabled: true`; nerv-task — `task.yaml` exists;
  nerv-release — `release.yaml` exists. `local` and `repo` scopes need it;
  otherwise the CLI says which `init` to run.
- **Initialization is each tool's switch** (user decision, 2026-12-15:
  "vamos por la segunda"): the global file is the base of every
  *initialized* repository only. In a repository the tool was never
  initialized in, the tool stays inactive exactly as today, whatever the
  global file holds.
- `enabled` (nerv) is read from the repository file only; global and local
  `enabled` are ignored, so NERV never turns on everywhere and the
  SessionStart bash gate stays as it is.

### Readers

- nerv orchestrator skill, `/nerv:status`, `/nerv:init`: read
  `nerv config show --json` instead of the two YAML files.
- nerv-task skill and `/task:*` commands: read `nerv-task config show --json`.
- nerv-release Go loaders (`deployconfig`, `releaseconfig`, the personal
  `userProviderValue` lookups) load through the kit resolver; its skills and
  commands read `nerv-release config show --json`.
- `/task:setup`, `/release:setup`, `/release:deploy-setup` keep writing the
  structured sections themselves but ask the same three-way save scope
  (structures can live globally now), write the chosen file, and validate it
  afterwards with `config show --json`.

### Clean-up (always offered)

What a migration does, per tool, each with a backup and a report:

- Global: move `defaults.<section>` into the top level of the same global
  file and remove `defaults:`. When both hold a key with different values,
  a terminal run asks which to keep; a non-terminal run keeps the top-level
  value and reports it. *(Builder-check call.)*
- Repository: move personal keys out of the repository file into the local
  file (ensuring the ignore rule); remove `tasks:`, `release:` and `deploy:`
  blocks from nerv's `config.yaml` once the tool's own file holds them; the
  existing old-shape conversions stay. A tool section whose tool is not
  installed, or whose file does not hold it yet, is left in place and
  reported. One backup directory per run (`.nerv/backups/migrate-<ts>/` for
  repository files, `<file>.bak-migrate-<ts>` for global files) and a
  rollback of every file when a step fails, as `nerv migrate` does today.
  *(Builder-check call.)*
- Offered where:
  - `install` / `upgrade` of each tool offer the global migration
    (`[y/N]` on a terminal, a hint otherwise) — the existing
    `nerv migrate --user` and Infisical offers become this one offer.
  - In a NERV-enabled repository the SessionStart hook prints one line when
    the repository needs a migration, telling the session to offer
    `nerv migrate` to the user (same mechanism as `nerv update-notice`: a
    hidden `nerv` check, silent on any failure, printed every session while
    the repository still needs it). *(Builder-check call.)*
  - nerv-task gains `nerv-task migrate [--user] [--dry-run]`.
  - `doctor` keeps reporting.

## Delivery order

1. nerv-kit: resolver, merge, sources, save, ignore and prompt helpers;
   release a kit version.
2. nerv: `config.yaml` through the kit; `configure --scope`, wizard, init,
   `config show`, orchestrator and command prose.
3. nerv-task: loader, `configure --scope`, `config show`, `migrate`, prose.
4. nerv-release: loaders, `configure --scope`, `config show`, prose.
5. Clean-up offers: global migration in install/upgrade, the SessionStart
   repository notice, removal of `defaults:`.

Each step ships on its own feature branch and PR, with tests (mocked file
system and runner, no network).

## Left to the builder

- Package and type names in the kit; how `config.Document` is moved.
- Exact help and error wording beyond the strings quoted above.
- Whether `config show` lives under `config` or `configure --print --json`.
- Test layout per repository.
