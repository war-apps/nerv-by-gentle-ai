---
description: Show NERV activation, config resolution and change status for this repo
---

# /nerv:status

Report NERV's state for the current repository. Read-only. Keep the output
short and imperative — this is a status check, not a narrative.

1. **Activation.** Check whether `.ai-workflow/config.yaml` exists in the repo root
   and contains `enabled: true`. Report `NERV: active` or `NERV: inactive`
   accordingly. If inactive, stop here — nothing else applies.

2. **Config resolution.** Run `nerv config show --json --cwd <repo>`: it
   merges `<repo>/.ai-workflow/config.local.yaml` (local scope, only this
   user), `<repo>/.ai-workflow/config.yaml` (repository scope) and the user
   config (the path `nerv configure --print --json` reports as `config_path`:
   `~/.config/ai-workflow/config.yaml` on Linux, `%AppData%\ai-workflow\config.yaml`
   on Windows) (global scope), highest first. Print a summary from its
   `sources`: which keys came from the local file, which from the
   repository file, which from the global file, and which keep a built-in
   default (no source). Print each of its `warnings` as is. Also print one line: `nerv-task: installed (task:dispatcher
   available)` or `nerv-task: not installed`; when it is installed, add
   that `/task:timers` shows the running timers. Also print
   `artifacts.commit: <resolved value>`
   (`with-change` | `at-close` | `never`; built-in default `at-close` when no file sets it).

3. **gentle-ai version check.** Run `gentle-ai --version` and parse the
   first token as `MAJOR.MINOR.PATCH` (e.g. `5.1.0`). Compare against the
   version this NERV release was tested against — `5.1.0` (the
   repository README's Requirements). Print both versions.
   - Major `!= 5`: print "NERV requires gentle-ai 5.x; found X.Y.Z" and
     mark status degraded.
   - Major `== 5` but minor/patch differ from `5.1.0`: print an
     informational note only.
   Never block on either case.

4. **Active runs.** If `odd/tasks/` exists in the repo, list each FULL
   run's ODD feature document `odd/tasks/{feature}.md` whose run folder
   `odd/{feature}/nerv/state.yaml` has no `closed_at`: its `S#` count, its
   `## Tasks` rows by `Status` (`done` of total), and which NERV-owned
   artifacts are present in `odd/{feature}/nerv/` (for example
   `run-summary.md`). Also list each DIRECT or LIGHT run whose
   `.nerv/runs/{run-id}/state.yaml` has no `closed_at`: its run id, its
   `path` and which artifacts are present in that folder (these runs have
   no ODD document). If no run is active, say so plainly. For each
   active run, also read `.nerv/locks/{run-id}.lock` if present (read-only — never refresh or
   delete it from this command) and print `lock: session <session_id>,
   step <step>, waiting_on <waiting_on> — fresh (heartbeat <N.N>m ago)`,
   `… — held: parked on a user gate (heartbeat <N.N>m ago)` when
   `waiting_on` is `user` whatever the age, `… — stale (heartbeat <N.N>m
   ago)`, or `lock: none` when the file is absent; an unreadable or
   partial lock, or one without a parseable `heartbeat_at`, prints `lock:
   unreadable — treated as held`. Fresh means `heartbeat_at` is under 15
   minutes old and `waiting_on` is not `user` (see the Orchestrator lock
   section of `nerv-orchestrator/SKILL.md`). A lock past that age is
   stale, not active: never describe that run as running, even when
   `heartbeat_at` equals `started_at` (a run that never refreshed it).

5. **Model/effort table.** Resolve every `nerv:<role>` launch's
   model and effort per `nerv-orchestrator/SKILL.md`'s Configuration
   resolution → **Model and effort per role** (project `models.<role>` >
   user `models.<role>` > `from` phase in `~/.gentle-ai/state.json` >
   plugin default). Locate the installed cache at
   `~/.claude/plugins/cache/nerv/nerv/<version>/` (the `installPath` of
   `nerv@nerv` in `~/.claude/plugins/installed_plugins.json`, or the single
   version directory present there) and look up each role's cached
   frontmatter effort at `<installPath>/agents/<role>.md`; if that cache
   directory is missing, print `cache: not found` once and leave `cached
   effort` blank for every row. Print one table:

   | role | name | purpose | gentle-ai equivalent | model | effort | source | cached effort |
   |---|---|---|---|---|---|---|---|
   | ... | ... | ... | ... | ... | ... | project\|user\|gentle-ai:\<phase\>\|default | ... |

   When `~/.gentle-ai/state.json` has phase assignments but not the
   role's `from` phase, the role keeps its plugin default: print its
   source as `gentle-ai:<phase> (missing; plugin default)`.

   Take `name`, `purpose` and `gentle-ai equivalent` (`-` when none;
   otherwise the `jd-*` or native `review-*` agents the role covers,
   comma-separated) per role from `nerv configure --print --json`
   (`models[].display_name`, `models[].purpose` and
   `models[].gentle_ai_equivalent`); they are informational and never
   affect resolution.

   Then print a closing line: `models: in sync` when every role's resolved
   effort matches its cached frontmatter effort, or `models: N role(s)
   drift — run nerv apply-models` otherwise (`N` = the
   count of mismatched roles). Read-only — never write the configuration files,
   `state.json`, or any cached agent file.

6. **Phase note.** Always print, verbatim: "Phase 5 adds the orchestrator
   lock and safe resume."

Do not modify any file. Do not launch any agent other than for the reads
above.
