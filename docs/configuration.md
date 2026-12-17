# Configuration schema

Every Nerv by Gentle-AI setting lives in one of three files with the same
schema, highest first:

| Scope | File | Who sees it |
|---|---|---|
| local | `<repo>/.ai-workflow/config.local.yaml` | only you: git ignores it (`.ai-workflow/*.local.yaml*` in `.gitignore`, which nerv adds) |
| repository | `<repo>/.ai-workflow/config.yaml` | the team: committed |
| global | `~/.config/ai-workflow/config.yaml` | only you, in every repository |

A higher file overrides a lower one key by key (maps merge, a scalar or a
list replaces the lower one whole); a key no file sets keeps its built-in
default. NERV itself runs only in repositories initialized for
NERV (`enabled: true` in the repository file). `enabled`, `tasks`,
`release` and `deploy` are read from the repository file only, and the
personal keys (the user-scope provider keys, `tasks.timer_store`,
`tasks.stale_after_hours`) never from it: nerv ignores them there with a
warning naming nerv-task's local or global `task.yaml` to move them to.

`nerv config show --json [--cwd <dir>]` prints the resolved configuration:
`values`, `sources` (the scope each value came from) and `warnings`; the
plugin's commands and the orchestrator read it instead of the files.
`nerv configure --set key=value --scope global|repo|local` saves a key to
one file (default global; repo and local need an initialized repository),
and the interactive wizard asks where to save when it runs inside one (an `--answers` run saves globally). Repository writes keep no `.bak` file: git history is their backup. Task, release and deploy
settings are not nerv's: they belong to the nerv-task and nerv-release
tools and live in their own files (see
[Task, release and deploy settings](#task-release-and-deploy-settings)).
`~/.config/ai-workflow` is
`os.UserConfigDir()`: `$XDG_CONFIG_HOME` when set on Linux,
`~/Library/Application Support` on macOS and `%AppData%` on Windows. The
repository's `.nerv/` folder is runtime only (artifacts, the orchestrator
lock under `.nerv/locks/`, logs) and ignores itself with a `.nerv/.gitignore`
of `*`. Each run's ODD feature document (`odd/tasks/<feature>.md`) and NERV
run folder (`odd/<feature>/nerv/`) are committed per `artifacts.commit`.

The repository's committed nerv folder is `.ai-workflow/`:

```
.ai-workflow/
  config.yaml      # nerv's project configuration (this page)
  task.yaml        # nerv-task's repository settings, when it is installed
  release.yaml     # nerv-release's repository settings, when it is installed
  providers/       # the repository's own task or release providers, read by those tools
```

nerv itself reads only `config.yaml`; the other entries belong to the
NERV-ecosystem tools and are documented with them.

The files used before are no longer read:

- `<repo>/.ai-workflow.yml` and the user `config.yml` (5.0.0-alpha.1): every
  command refuses (exit 1) while one exists, with `run "nerv migrate" to
  move it` (`nerv migrate --user` for the user file), even next to the new
  file, so their settings are never silently ignored;
- `~/.claude/nerv/nerv.yaml` and `<repo>/.nerv/nerv.yaml` (4.2.0): when only
  an old file exists, every command behaves as unconfigured and prints one
  line naming it and saying that `nerv migrate` moves it.

```yaml
# global config.yaml, <repo>/.ai-workflow/config.yaml and config.local.yaml: same schema
enabled: true                       # project scope only: activates NERV in this repo
skills:                             # stacks per consuming role; names must exist in .atl/skill-registry.md
  testing: [tdd, playwright-best-practices]                        # ritsuko, kaworu, maya
  code: [dotnet-best-practices, typescript-best-practices]         # pilots
  best-practices: [best-practices, solid-principles, clean-code-guard]  # balthasar
  architecture: [hexagonal-architecture, c4-architecture]          # melchior
  audit: [security-review, clean-code-guard]                       # audit passes, melchior audit
models:                             # per-role model and effort; project overrides user, key by key
  misato: { model: fable, effort: high }
  melchior: { from: jd-judge-b }     # inherit gentle-ai's assignment for that phase (state.json)
  aoba: { model: sonnet, effort: low }
critical_paths: [auth/, payments/, migrations/, infra/]            # Hyuga auto-critical
artifacts:
  commit: at-close                  # when odd/tasks/<feature>.md and odd/<feature>/nerv/ are committed: with-change | at-close | never (default: at-close)
git:
  base_branch: develop              # default base for the worktree offer
  worktree: ask                     # ask | always | never
  worktree_pattern: ".claude/worktrees/{slug}"   # where task worktrees are created; {slug} {branch} {prefix} {id} {repo}
                                                  # `nerv configure`'s wizard offers default / herdr-tui / herdr-app /
                                                  # custom, each herdr row only when that one is installed; it reuses
                                                  # that herdr's worktrees directory as <directory>/{repo}/{slug}
  branch_pattern: "feature/{prefix}-{id}-{slug}"   # {prefix}/{id} come from the run.started task_ref (tw-123)
  commit_ref_pattern: "({PREFIX}-{id})"
```

## Task, release and deploy settings

nerv 6.6 and earlier shipped optional extensions (the `task` and `release`
plugins, with their providers) that read `tasks:`, `release:`, `deploy:`
and their `defaults.<section>` seeds from these files. Those extensions
are now separate tools with their own configuration files:

| Settings | Tool | Repository file | Personal/global file |
|---|---|---|---|
| `tasks:` | [nerv-task](https://github.com/war-apps/nerv-task-by-gentle-ai) | `.ai-workflow/task.yaml` | `task.yaml` next to the user `config.yaml` |
| `release:`, `deploy:` | [nerv-release](https://github.com/war-apps/nerv-release-by-gentle-ai) | `.ai-workflow/release.yaml` | `release.yaml` next to the user `config.yaml` |

Install them with `nerv install --tools nerv-task,nerv-release`, and set
their settings through their own commands (`nerv-task init`,
`nerv-release init`, `nerv-task configure`); see each tool's documentation
for its schema. nerv reads none of these sections, and only
`nerv migrate` changes them: it moves a `tasks:`, `release:` or `deploy:` section
(and the user file's `defaults.<section>` seeds and personal keys) into
the tool's file when the tool is installed, keeping every key it cannot
move where it is and reporting it (see
[commands.md](commands.md#nerv-migrate) and
[migration.md](migration.md)). `nerv doctor` reports a pending move.

`models:` assigns a per-role `model` and `effort` override, with project
overriding user key by key like every other section — each entry is an
inline map, one role per line, with `model`, `effort`, or `from` keys;
`from: <gentle-ai-phase>` inherits that phase's `model`/`effort` from
`~/.gentle-ai/state.json`'s `claude_phase_assignments`, and an explicit
`model`/`effort` on the same line wins over the inherited one. A role
absent from both `models:` files keeps the plugin default (see
[integration.md](integration.md#roles)). `model` and `effort` are
applied differently, because Claude Code itself treats them differently:
`model` is a per-call launch parameter, so Ikari reads the resolved
`models:` map (both scopes merged) and passes it to every agent launch —
it takes effect immediately, no reinstall needed. `effort` is honored only
from the launched agent file's own frontmatter, so it can only be applied
by rewriting the cached agent files themselves: `nerv apply-models` reads
`models:` from the **user-scope** file only (`~/.config/ai-workflow/config.yaml`)
and rewrites `model:`/`effort:` in each affected `<role>.md` under the
plugin cache. Project-scope `models:` therefore applies to `model` only —
`effort` is not applicable at project scope, since project config cannot
reach into a user's local plugin cache. `nerv install` runs this same apply
step automatically at the end of its own cache refresh.
`/nerv:status` reports the resolved `models:` table (both scopes merged)
and warns when the cached agent frontmatter has drifted from it, so a
pending `nerv apply-models` run is visible without inspecting the cache by
hand.

### Roles and their gentle-ai equivalents

Every role below can be overridden under `models:`. A role is keyed by its
ID — the short lowercase slug that is also its agent name, its `nerv:<id>`
subagent type and its `models:` key — and shown with its full character
name (the Name column; `display_name` on each `nerv configure --print`
models row, the NAME column of the wizard's models table).

Two roles and one group were renamed: `melchor` is now `melchior`,
`kaji-audit` is now `gendo`, and the group `kaji-passes` is now
`audit-passes`. The old names stay accepted as legacy aliases wherever you
type or store a role: a `models.melchor` or `models.kaji-audit` key in
either configuration file keeps applying to the renamed role (`nerv configure --print`,
`nerv apply-models` and the wizard read it as `melchior` / `gendo`),
`nerv configure --set-model melchor=...` and the wizard's role prompt
accept the old role and group names, and any write stores the new ID once.
When a file holds both the old and the new key for a role, the new key
wins and the old one is dropped on the next write.

The gentle-ai
equivalents are the gentle-ai v4 agents whose duties the role covers (the
`jd-*` agents and the native `review-*` agents); roles with none show none.
Every gentle-ai v4 agent (the `GentleAIV4Agents` list in
`internal/config/models.go`) is claimed by at least one role, and a test
fails if one is left unclaimed. No two roles share an equivalent except the
pilots, which claim `jd-fix-agent` because fix routing goes through the
owning pilot, with kaworu writing the RED test first. Equivalents are informational only and never a `from:<phase>` value:
the native review agents (`review-*`) are not keys of
`claude_phase_assignments`. Only the `jd-judge` equivalents (melchior's
`jd-judge-b`, balthasar's `jd-judge-a`) double as a `from:` suggestion,
exposed separately as `from_phase`; only melchior and balthasar carry one.
The roles whose equivalents are only native `review-*` agents
(`gendo`, and `fuyutsuki` for his read-only refute mode) and the
pilots get no suggestion. casper and kaji (the compiler) claim no
equivalent, so no role judges work it authored or compiles. Neither changes how a model is
resolved. The same data is shown in the wizard's models table, in
`/nerv:configure` and `/nerv:status`, and as `display_name` / `purpose` /
`gentle_ai_equivalents` (an array) / `from_phase` on each
`nerv configure --print` models row. `gentle_ai_equivalent` carries the same
list joined with `, ` for readers of the original single-string field. Roles are addressable by group: `magi` (the three voters),
`pilots` (the implementers), `audit-passes` (the audit compiler and its
pass) and `all`.

| Role | Name | Group | Purpose | gentle-ai equivalent | Default model / effort |
|---|---|---|---|---|---|
| `misato` | Misato Katsuragi | | authors the plan (specs, design and tasks in the ODD document) | none | fable / high |
| `ritsuko` | Ritsuko Akagi | | intelligence, test planning, end-of-run docs | none | opus / high |
| `hyuga` | Makoto Hyuga | | task criticality, dependency waves, tracking | none | sonnet / medium |
| `melchior` | Melchior-Magi 1 | `magi` | MAGI vote: structure and security; security audit | `jd-judge-b`, `review-risk` | fable / high |
| `balthasar` | Balthasar-Magi 2 | `magi` | MAGI vote: software principles; readability audit | `jd-judge-a`, `review-readability` | sonnet / medium |
| `casper` | Casper-Magi 3 | `magi` | MAGI vote: process and documentation | none | sonnet / medium |
| `fuyutsuki` | Kōzō Fuyutsuki | | governance veto on new skills/scripts/commands; refutes severe audit findings | `review-refuter` | sonnet / medium |
| `kaworu` | Kaworu Nagisa | `pilots` | writes the failing tests first | `jd-fix-agent` | sonnet / medium |
| `shinji` | Shinji Ikari | `pilots` | backend pilot | `jd-fix-agent` | sonnet / medium |
| `asuka` | Asuka Langley Sohryu | `pilots` | frontend pilot | `jd-fix-agent` | sonnet / medium |
| `rei` | Rei Ayanami | `pilots` | data pilot (persistence, observability) | `jd-fix-agent` | sonnet / medium |
| `toji` | Tōji Suzuhara | `pilots` | infrastructure pilot (CI/CD, containers) | `jd-fix-agent` | sonnet / medium |
| `maya` | Maya Ibuki | | quality gate (tests, lint, build) | none | sonnet / medium |
| `kaji` | Ryoji Kaji | `audit-passes` | audit compiler | none | opus / high |
| `gendo` | Gendo Ikari | `audit-passes` | audit pass: test coverage, reliability, correctness, resilience, performance | `review-reliability`, `review-resilience` | sonnet / medium |
| `aoba` | Shigeru Aoba | | commits, PRs and run telemetry | none | sonnet / low |

### Configuring models and effort

The wizard's **Models** section (see "Setup" in [the README](../README.md))
prints the resolved table (role, model, effort, source — `override`,
`gentle-ai:<phase>`, or `default`; `gentle-ai:<phase> (missing; plugin
default)` when `~/.gentle-ai/state.json` has phase assignments but not
that phase — plus each role's full name, what it does and its gentle-ai
equivalent) and a
legend for the group shortcuts, then lets you
edit it role by role, or
by group (`magi`, `pilots`, `audit-passes`, `all`), until you type `done`.
For each role it asks for a model (`sonnet`/`opus`/`haiku`/`fable`/
`inherit`, a custom `claude-...` id, or `from:` a gentle-ai phase listed
from `~/.gentle-ai/state.json`, with the role's own `from_phase` listed
first and marked `(equivalent)`; roles without one get no mark) and an effort (`low`/`medium`/`high`/
`xhigh`/`max`), with Enter keeping the current value; `reset <role|group>`
clears an override back to the plugin default. Confirming writes the block
to the user-scope `config.yaml`, after backing up the file to
`<path>.bak-models-<yyyyMMdd-HHmmss>`, then offers to run
`nerv apply-models` immediately.

Non-interactively, `nerv configure --set-model role=model[/effort]` (or
`role=from:<gentle-ai-phase>`, or `role=default` to clear an override)
applies one role's override at a time to the same user-scope file; pass it
repeatedly for a batch. This always edits the user-scope file — project
scope has no dedicated command, since project-scope `models:` only ever
affects `model` (see above). Edit the project `.ai-workflow/config.yaml` `models:`
block by hand for that case, using the same inline-map syntax and `from:`
behavior described above.

You can also skip both the wizard and `--set-model`, and edit the
`models:` block by hand in either configuration file, then run
`nerv apply-models` yourself. Either way, restart Claude Code afterwards
for the change to take effect.
