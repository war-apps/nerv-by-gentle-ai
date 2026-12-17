# Configuration scopes, step 5: clean-up offers

Objective: old configuration is cleaned up on offer in nerv-kit, nerv-task, nerv-release and nerv. Each repository has a branch `feature/config-cleanup` off `develop` and its own PR with `--base develop`.
Plan: `docs/superpowers/plans/2026-12-16-config-scopes-cleanup.md`, executed natively. Runner: `go test ./...`, plus bash for the hook. Delivery: one PR per repository; kit v0.3.0 is tagged only on the user's yes.

## Specs

- S1. Original request: "limpieza general de configuraciones viejas"; "la migracion se debe ofrecer". Design spec: "Old configuration is cleaned up on offer, with a backup, for both the global file and the repository files."
- S2. The global fold: "move `defaults.<section>` into the top level of the same global file and remove `defaults:`. When both hold a key with different values, a terminal run asks which to keep; a non-terminal run keeps the top-level value and reports it."
- S3. The repository move: "move personal keys out of the repository file into the local file (ensuring the ignore rule)".
- S4. Offered where: "`install` / `upgrade` of each tool offer the global migration (`[y/N]` on a terminal, a hint otherwise)"; "In a NERV-enabled repository the SessionStart hook prints one line when the repository needs a migration, telling the session to offer `nerv migrate`"; "`doctor` keeps reporting".
- S5. nerv `migrate --user` stops moving keys under `defaults:`. A tool section whose tool is not installed is left in place and reported.

## Tasks

| ID | Specs | Repo | Route | Status | Commit |
|----|-------|------|-------|--------|--------|
| A1+A2 | S2, S3 | nerv-kit | inline | done | 44b9898 |
| B1 | S2, S3 | nerv-task | inline | done | 1d2affc |
| B2 | S4 | nerv-task | inline | done | abf8b5c |
| C1 | S2 | nerv-release | inline | done | 3797a04 |
| C2 | S3 | nerv-release | inline | done | b6176c6 |
| C3 | S4 | nerv-release | inline | done | 3482122 |
| D1 | S5 | nerv | inline | done | f507a61 |
| D2 | S3 | nerv | inline | done | 080acf1 |
| D3 | S4 | nerv | inline | done | 2f19501 |

Route evidence: the tasks run one after another and each depends on the kit, so no writer trigger fires.

## Log

- L1 (2026-12-16): "avancemos con el paso 5"; the plan was approved with "si".
- L2: Ruling. The kit keeps nerv-task's action names (`move`, `drop`, `keep-local`, `drop-duplicate`, `keep-top-level`, `use-defaults`) and adds only `report`, so nerv-task's `--json` output stays identical. The plan listed `CopyToLocal` instead of `move`.
- L3: Ruling. `MovePersonal` refuses any symlinked `.ai-workflow` directory. nerv-task allowed one that pointed inside the repository, so this is stricter. It also refuses a git-tracked local file, which nerv-task did not check.
- L4: Ruling. A1 and A2 are one commit, because both live in one file that shares its helpers.
- L5: A1+A2 are done. The kit's `go vet` and `go test ./...` pass. Next: open the kit PR, then tag v0.3.0 on the user's yes.
- L6: A review finding: in a linked worktree the local file may be the main worktree's, so its own directory and repository are now the ones checked (symlinks, ls-files) and ignored. It was reproduced with two tests that failed first. The kit commit was amended to 44b9898.
- L7: The kit v0.3.0 is released: PR #13 to develop (with fix 3911d29, which folds key case as Load does, from a review finding), release PR #14 to main, annotated tag v0.3.0 on b56833c, back-merge PR #15.
- L8: B1 is done (1d2affc). The differential check of `nerv-task migrate` in 7 modes is identical (stdout, stderr, exit code, files). The script is D:\projectsSync\.assets\scripts\nerv-task-by-gentle-ai\2026-12-16\diff-migrate.sh.
- L9: B2 is done (abf8b5c). Ruling: `upgrade` makes the offer itself, because the install it re-runs goes through the runner with no terminal and its output is discarded. The `runUpgrade` wiring has no test, since it needs the network. The nerv-task gate passes, and the real global task.yaml is unchanged.
- L10: Part C is done in nerv-release: C1 3797a04, C2 b6176c6, C3 3482122, all with the gate passing. Rulings:
  - `migrate --user` now also folds `defaults:`. TestMigrate_GlobalScriptTargetsAreRenamedWithUser was updated: it expects the fold and two backups, the first one holding the original.
  - The install offer now defaults to No (`Migrate <path> now? [y/N]: `), per Decision 6.
  - `--json` never writes.
  - A deploy target's personal key is reported with `nerv-release configure --scope local --set <provider>.<key>=<value>`. The provider comes from the new `workflowconfig.TargetUserKeyProviders`.
- L11: An automated security review found terminal escape injection: repository values were printed raw in the migrate prompts and lists. Fixed in nerv-release 1c8a5ce and in nerv-task 2f0d088 (values are quoted with strconv.Quote when they contain control characters), each with a RED→GREEN test.
- L12: nerv D1 to D3 are done; the full gate passed for each (go vet, go test ./..., hook suite 23/23).
  - D1 (f507a61): `migrate --user` moves the user sections and the `defaults.<section>` seeds to the top level of task.yaml and release.yaml. Ruling: a section whose tool is not installed stays in config.yaml, with the warning `user config: <sections> kept: <tool> is not installed`. The tests that pinned the old `defaults:` behavior were replaced.
  - D2 (080acf1). Ruling: nerv does not move tool keys itself. It runs each installed tool's own `migrate --cwd <top>` with the real terminal (RunBinary), and only when that tool's read-only check reports pending (`nerv-task migrate --dry-run --json` changes, or `nerv-release migrate --json` pending). This keeps one owner per file. nerv's config.yaml has no personal keys of its own: `tasks.*` are RepoOnly sections that move to task.yaml. nerv-release is skipped when the legacy hand-off already ran it.
  - D3 (2f19501): hidden `nerv migrate-notice`, bounded to 3s and always exit 0. It is wired into the SessionStart hook after update-notice, and doctor's migration row names the tool files. Ruling: the orchestrator skill was left unchanged, because the notice line itself tells the session to offer `nerv migrate`.
  - Next: the final whole-branch review across the four repos, then the PRs (push and merge only with the user's yes).
- L13: Final review (independent reviewer, read-only). Fixed:
  - C1, the tools' part (nerv bbda81d). Without a terminal, nerv migrate names each tool's run instead of running it, because the tool would drop the personal keys unasked. A tool's failure is named: its exit 1 stays 1, any other failure is exit 2. The usage text no longer claims tool runs are rolled back. The notice wording no longer implies that nerv migrate is safe to run unasked.
  - I1 and I2 (nerv-release 02c2877). The install offer is warning-only. upgrade makes the offer itself.
  - Deferred:
    - I3: the kit's ExecRunner sets no WaitDelay, so on Windows a git grandchild can keep the 3s bound from holding. This needs a kit release.
    - Minors M1-M5:
      - raw repository values in nerv `Render` and in the legacymigrate warnings;
      - nerv-release gates computed before the legacy conversion;
      - "nothing to migrate" printed before the tool runs;
      - `FoldDefaults` drops a non-mapping `defaults:` without reporting it;
      - nerv-release partial-failure output.
  - Open, waiting for the user: C1's legacy hand-off. nerv runs `nerv-release migrate --cwd <top>` through the runner, with no terminal, so the new personal step drops the repository's personal keys unasked.
- L14 (2026-12-16): user chose "--skip-personal flag (Recommended)" for C1's hand-off. Done:
  - nerv-release a214f05 adds `migrate --skip-personal`, which also applies with `--json`.
  - nerv 648d40c passes `--skip-personal` in the hand-off and no longer skips nerv-release's own run afterwards. The printed command omits the flag.
  - Cost: an older nerv-release that lacks the flag makes the hand-off fail with exit 2. This is noted in the CHANGELOG.
  - The gates pass in nerv-release and in nerv.
- L15 (2026-12-16/17): Delivered. Each step ran after the user's yes.
  - PRs to develop: nerv-task #27, nerv-release #23, nerv #222. All were merged with CI green.
  - nerv-release v3.0.0 (#25, back-merge #26).
    - The first cut, 2.2.0 (#24), was merged to main but the release guard stopped it: `release-infisical`'s plugin.json was still 1.1.0. No tag was made; the `chore(release): 2.2.0` commit stays in main's history.
    - Ruling: the release is a major (3.0.0), not 2.2.0. develop also held the Infisical source provider, whose `feat(deploy)!` (c5daea4) moved the Infisical keys to `deploy.providers.infisical`. Its breaking change, the provider and its two fixes were added to the CHANGELOG.
  - nerv-task v1.3.0 (#28, back-merge #29).
    - Minor: "initialized" means `.ai-workflow/task.yaml` exists, so repository files are read as before.
    - A Security section names the tracked-local-file refusal, the symlink refusal and the quoted control characters.
  - Both CHANGELOGs keep an empty `## [Unreleased]` heading above the release: nerv-release's docs test pins it.
  - The merged feature and release branches were deleted locally and on origin in nerv, nerv-task, nerv-release and nerv-kit.
  - Pending:
    - nerv's release. Its CHANGELOG can name nerv-release 3.0.0 as the version with `--skip-personal`.
    - I3 and M1-M5 (L13).
