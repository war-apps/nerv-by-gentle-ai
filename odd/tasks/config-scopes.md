# Configuration scopes — nerv (delivery step 2)

Objective: nerv's `config.yaml` resolves from global, repository and local files, and every save can target one of them.
Branch: `feature/config-scopes` · Delivery: single PR to develop · Runner: `go test ./...` (+ `bash tests/hook-session-start.test.sh`)
Plan: `docs/superpowers/plans/2026-12-15-config-scopes-nerv.md` · Design: `docs/superpowers/specs/2026-12-15-config-scopes-design.md`

## Specs

- S1 — "quiero configurar un repo un poco diferente al global por eso": a repository's `.ai-workflow/config.yaml` and `.ai-workflow/config.local.yaml` override the global `config.yaml` key by key.
- S2 — "hagamos lo de los archivos .local, que el cli lo agregue al gitignore": saving to the local file adds `.ai-workflow/*.local.yaml*` to `.gitignore`; personal keys are never read from the repository file.
- S3 — "vamos por la segunda": the global file only matters in repositories initialized for NERV; `repo`/`local` saves need `enabled: true`.
- S4 — the plugin's prose reads `nerv config show --json` instead of merging files; `/nerv:configure`, `/nerv:init` and the wizard offer the save scope.
- S5 — "la migracion se debe ofrecer": out of scope here (delivery step 5).

## Tasks

| ID | Specs | Route | Status | Commit |
|---|---|---|---|---|
| T1 kit v0.2.0, rules, paths, Initialized | S1-S3 | inline | done | 97c0f9a |
| T2 `nerv config show --json` | S1, S2, S4 | inline | done | d198bc0 |
| T3 `configure --set --scope`, `--cwd` | S1-S3 | inline | done | 355cd61 |
| T4 wizard scope question | S3, S4 | inline | done | 36f057d |
| T5 prose and docs | S4 | inline | done | e22b2d0 |
| T6 gate, manual check, this record | S1-S4 | inline | done | (this commit) |

## Log

- L1 (2026-12-15, user): "quiero configurar un repo un poco diferente al global por eso" — "el config.yaml, task.yaml y release.yaml" — "hagamos lo de los archivos .local, que el cli lo agregue al gitignore. la migracion se debe ofrecer" — "vamos por la segunda".
- L2: step 1 (nerv-kit `layered`, v0.2.0) released; this is step 2 of 5 (then nerv-task, nerv-release, migration offers).
- L3 (rulings): overriding layers write a value even when it equals the built-in default (`config.SetManagedValueInLayer`); the wizard asks the scope on its own scanner with the kit's text; the orchestrator's legacy model-key rule now reads the merged view.
- L4 (evidence): `gofmt -l .` empty, `go vet ./...` clean, `go test -count=1 ./...` green, hook test 18 passed / 1 skipped; manual check with the built binary in a scratch repository: `config show` reported `git.base_branch: repo`, `git.worktree: local`, and `.gitignore` gained `.ai-workflow/*.local.yaml*`.
- L5: final whole-branch review (fresh reviewer): no critical; 5 important fixed in b0ff8fa, each with a RED→GREEN test (skills category written alone in a layer, --print never writes, --answers wizard never asks the scope, personal-key warning names task.yaml, no .bak in the repository); 5 minors deferred.
- L6: next — push and PR to develop on the user's OK; then step 3 (nerv-task).
