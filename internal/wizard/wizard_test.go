package wizard_test

import (
	"gopkg.in/yaml.v3"

	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	nerv "github.com/war-apps/nerv-by-gentle-ai"
	"github.com/war-apps/nerv-by-gentle-ai/internal/config"
	"github.com/war-apps/nerv-by-gentle-ai/internal/configure"
	"github.com/war-apps/nerv-by-gentle-ai/internal/wizard"
	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"
)

// fixtureLF mirrors the real config.yml shape (every managed key at its
// built-in default), LF line endings — port of tests/configure.test.ps1's
// $fixtureLf, trimmed to the fields the Go wizard's User-config section
// actually asks about (the exotic known_projects:/sources:/sources_howto:
// preservation is already covered by internal/config's own P1a suite; this
// file exercises the wizard's own prompt flow and section wiring).
const fixtureLF = "" +
	"enabled: true\n" +
	"skills:                             # stacks per consuming role; names must exist in .atl/skill-registry.md\n" +
	"  testing: [tdd, playwright-best-practices]                        # ritsuko, kaworu, maya\n" +
	"  code: [dotnet-best-practices, typescript-best-practices]         # pilots\n" +
	"  best-practices: [best-practices, solid-principles, clean-code-guard]  # balthasar\n" +
	"  architecture: [hexagonal-architecture, c4-architecture]          # melchior\n" +
	"  audit: [security-review, clean-code-guard]                       # audit passes, melchior audit\n" +
	"critical_paths: [auth/, payments/, migrations/, infra/]            # Hyuga auto-critical\n" +
	"git:\n" +
	"  base_branch: develop              # default base for the worktree offer\n" +
	"  worktree: ask                     # ask | always | never\n" +
	`  worktree_pattern: ".claude/worktrees/{slug}"   # where task worktrees are created; {slug} {branch} {prefix} {id}` + "\n" +
	`  branch_pattern: "feature/{prefix}-{id}-{slug}"   # prefix comes from the provider (tw)` + "\n" +
	`  commit_ref_pattern: "({PREFIX}-{id})"` + "\n" +
	"tasks:\n" +
	`  provider: teamwork                # teamwork | none ; "ask" when absent` + "\n" +
	"  ask_when_missing: true            # preflight asks task + worktree + branch if no active task\n" +
	"  subtasks_per_wave: false\n" +
	"  timer_store: ~/.claude/work/timers.json\n" +
	"  rounding_minutes: 15\n" +
	"  providers:                        # one block per provider, only the enabled one is required\n" +
	"    teamwork:\n" +
	"      task_ref_prefix: tw           # {prefix} in branch_pattern / commit_ref_pattern\n" +
	"      assignee_id: 686035           # user scope\n" +
	"      default_project_id: 1271726\n" +
	"      default_tasklist_id: 3951970\n" +
	"      stages: { inDev: DESARROLLO, testing: TESTING, implemented: IMPLEMENTA, blocked: BLOQUEA, canceled: CANCEL, pending: PENDIENTE, analysis: ANALISIS }\n" +
	"artifacts:\n" +
	"  commit: at-close                  # with-change | at-close | never (default: at-close)\n"

func fixedNow() time.Time { return time.Date(2026, 9, 29, 15, 4, 5, 0, time.UTC) }

func lookPathNone(string) (string, error) { return "", os.ErrNotExist }

// lookPathHerdr fakes herdr present on PATH, everything else absent.
func lookPathHerdr(name string) (string, error) {
	if name == "herdr" {
		return "/usr/local/bin/herdr", nil
	}
	return "", os.ErrNotExist
}

// herdrGetenv fakes the environment lookup the git.worktree_pattern menu's
// herdr detection uses: only APPDATA resolves (to appData), matching the
// Windows config-path branch; every other name is unset.
func herdrGetenv(appData string) func(string) string {
	return func(name string) string {
		if name == "APPDATA" {
			return appData
		}
		return ""
	}
}

// lookPathHerdrApp fakes only herdr-app present on PATH.
func lookPathHerdrApp(name string) (string, error) {
	if name == "herdr-app" {
		return "/usr/local/bin/herdr-app", nil
	}
	return "", os.ErrNotExist
}

// lookPathHerdrBoth fakes both the herdr TUI and herdr-app on PATH.
func lookPathHerdrBoth(name string) (string, error) {
	if name == "herdr" || name == "herdr-app" {
		return "/usr/local/bin/" + name, nil
	}
	return "", os.ErrNotExist
}

// writeHerdrAppSettings writes herdr-app's settings.json under
// <home>/.config/herdr-app, where internal/herdr.DetectApp reads it.
func writeHerdrAppSettings(t *testing.T, home, content string) {
	t.Helper()
	path := filepath.Join(home, ".config", "herdr-app", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeHerdrConfig writes a herdr config.toml under whichever location
// internal/herdr.Detect resolves for runtime.GOOS on this test host,
// mirroring its own config-path rule instead of assuming one OS.
func writeHerdrConfig(t *testing.T, home, appData, content string) {
	t.Helper()
	var path string
	if runtime.GOOS == "windows" {
		path = filepath.Join(appData, "herdr", "config.toml")
	} else {
		path = filepath.Join(home, ".config", "herdr", "config.toml")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func noRunner() *runnertest.FakeRunner { return &runnertest.FakeRunner{} }

func testPaths(root, home string) configure.Paths {
	return configure.Paths{
		Config:    filepath.Join(root, "config.yml"),
		State:     filepath.Join(home, ".gentle-ai", "state.json"),
		SkillsDir: filepath.Join(home, ".claude", "skills"),
	}
}

func writeFixture(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(fixtureLF), 0o644); err != nil {
		t.Fatal(err)
	}
}

func skipAll() wizard.Options {
	return wizard.Options{SkipSkills: true, SkipModels: true, SkipRepos: true, NoRefresh: true}
}

func countBackups(t *testing.T, root string) int {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, "config.yml.bak-configure-*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(matches)
}

// ---------------------------------------------------------------------------
// Case group F (tests/configure.test.ps1's ~403-424): every prompt
// answered with an actual blank line -> every prompt keeps its current
// value, the config is left byte-identical, and no backup is written.
//
// A genuinely empty reader is a different case now (P3.1.2's EOF-aborts
// fix): see TestRun_ReaderEndsAtFirstPrompt_AbortsWithoutWriteOrRunnerCall
// below. Blank line and EOF used to be indistinguishable (both fell
// through readLineOr's own default); this test used to exercise that by
// passing a wholly empty reader, which is exactly the incident the fix
// addresses — it now needs real blank lines instead.
// ---------------------------------------------------------------------------

func TestRun_AllBlankAnswers_ByteIdenticalNoBackup(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}

	opts := skipAll()
	opts.Paths = paths

	// git(5) + skills(5) + critical_paths(1) + artifacts.commit(1) = 12
	// prompts, every one a real blank line (not exhaustion). The fixture's
	// tasks: block is not core's: nothing asks about it.
	in := strings.NewReader(strings.Repeat("\n", 12))

	var out bytes.Buffer
	summary, err := wizard.Run(deps, in, &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	if summary.Changed {
		t.Errorf("Changed = true, want false; output:\n%s", out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != fixtureLF {
		t.Errorf("config mutated on all-blank answers:\ngot:\n%s\nwant:\n%s", got, fixtureLF)
	}
	if n := countBackups(t, root); n != 0 {
		t.Errorf("backups = %d, want 0", n)
	}
	if strings.Contains(out.String(), "Restart Claude Code") {
		t.Error("expected no restart reminder when nothing changed")
	}
}

// ---------------------------------------------------------------------------
// P3.1.2 (EOF aborts): a reader that ends at the very first prompt (no
// lines at all, i.e. immediate EOF — the same shape a redirected
// /dev/null gives the wizard) must abort with ErrInputClosed, write
// nothing, write no backup, and never call the process runner. This is
// the exact incident case: `nerv configure --home <tmp> < /dev/null`.
// ---------------------------------------------------------------------------

func TestRun_ReaderEndsAtFirstPrompt_AbortsWithoutWriteOrRunnerCall(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	runner := &runnertest.FakeRunner{}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: runner, Now: fixedNow, LookPath: lookPathNone}

	opts := skipAll()
	opts.Paths = paths

	var out bytes.Buffer
	_, err := wizard.Run(deps, strings.NewReader(""), &out, opts)
	if !errors.Is(err, wizard.ErrInputClosed) {
		t.Fatalf("Run() error = %v, want ErrInputClosed", err)
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != fixtureLF {
		t.Errorf("config mutated despite EOF abort:\ngot:\n%s\nwant:\n%s", got, fixtureLF)
	}
	if n := countBackups(t, root); n != 0 {
		t.Errorf("backups = %d, want 0", n)
	}
	if calls := mutatingCalls(runner.Calls); len(calls) != 0 {
		t.Errorf("mutating calls = %+v, want none: an aborted wizard must never touch the process runner", calls)
	}
}

// ---------------------------------------------------------------------------
// P3.1.2 (EOF aborts): a reader that answers every user-config prompt
// (with real blank lines, keeping every value unchanged, so section 1
// never even reaches its own write-confirmation) but ends exactly at the
// wizard's final "apply and refresh" gate must abort there too: nothing
// gets applied to the plugin cache and the process runner is never
// called, even though many earlier prompts were already answered —
// the same all-or-nothing guarantee, exercised at the very end of the
// wizard instead of the very start.
// ---------------------------------------------------------------------------

func TestRun_ReaderEndsAtApplyAndRefreshPrompt_AbortsWithoutRunnerCall(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	runner := &runnertest.FakeRunner{}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: runner, Now: fixedNow, LookPath: lookPathNone}

	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipModels: true, SkipRepos: true}

	// The 12 user-config prompts, every one a real blank line (no
	// change, no write-confirmation asked) — then nothing left for the
	// "Apply models to the plugin cache and refresh it now?" gate.
	in := strings.NewReader(strings.Repeat("\n", 12))

	var out bytes.Buffer
	_, err := wizard.Run(deps, in, &out, opts)
	if !errors.Is(err, wizard.ErrInputClosed) {
		t.Fatalf("Run() error = %v, want ErrInputClosed; output:\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Apply models to the plugin cache and refresh it now?") {
		t.Fatalf("expected the reader to have reached the apply-and-refresh prompt; output:\n%s", out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != fixtureLF {
		t.Errorf("config mutated despite EOF abort:\ngot:\n%s\nwant:\n%s", got, fixtureLF)
	}
	if calls := mutatingCalls(runner.Calls); len(calls) != 0 {
		t.Errorf("mutating calls = %+v, want none: install.ApplyModels/RefreshCache must never run", calls)
	}
}

// ---------------------------------------------------------------------------
// P3.1.3 (models section custom-id EOF): the models section's "6 custom
// model id" sub-loop used to read with s.prompt, which silently yields ""
// on a genuinely exhausted reader instead of signalling EOF — and "" never
// matches customModelIDRe, so the loop spun forever instead of aborting
// like every other prompt in the wizard. Guarded with a timeout so a
// regression fails this test instead of hanging the whole suite.
// ---------------------------------------------------------------------------

func TestRun_ModelsSection_CustomModelID_EOFAfterPrompt_AbortsWithoutWriteOrRunnerCall(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	runner := &runnertest.FakeRunner{}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: runner, Now: fixedNow, LookPath: lookPathNone}

	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipRepos: true, NoRefresh: true}

	var out bytes.Buffer
	in := modelsInput(&out,
		"balthasar", // single role
		"6",         // model choice: custom id
		// reader ends here: the custom-id sub-prompt gets genuine EOF
	)

	done := make(chan error, 1)
	go func() {
		_, err := wizard.Run(deps, in, &out, opts)
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, wizard.ErrInputClosed) {
			t.Fatalf("Run() error = %v, want ErrInputClosed; output:\n%s", err, out.String())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run() hung on the custom model id prompt after EOF; want ErrInputClosed")
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != fixtureLF {
		t.Errorf("config mutated despite EOF abort:\ngot:\n%s\nwant:\n%s", got, fixtureLF)
	}
	if n := countBackups(t, root); n != 0 {
		t.Errorf("backups = %d, want 0", n)
	}
	if calls := mutatingCalls(runner.Calls); len(calls) != 0 {
		t.Errorf("mutating calls = %+v, want none: an aborted wizard must never touch the process runner", calls)
	}
}

// P3.1.3 (models section custom-id re-prompt): an invalid custom model id
// (not matching ^claude-.+$) must still re-prompt instead of aborting, and
// a later valid id must be applied as the override — proving the EOF fix
// above didn't break the existing re-prompt behavior.
func TestRun_ModelsSection_CustomModelID_InvalidThenValid_AppliesOverride(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}

	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipRepos: true, NoRefresh: true}

	var out bytes.Buffer
	in := modelsInput(&out,
		"balthasar",   // single role
		"6",           // model choice: custom id
		"not-a-model", // invalid: doesn't match ^claude-.+$, re-prompts
		"claude-x",    // valid custom id
		"",            // effort: blank keeps current
		"done",        // finish the role loop
		"y",           // write confirm
	)
	summary, err := wizard.Run(deps, in, &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	if !summary.Changed {
		t.Fatalf("Changed = false, want true; output:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "Invalid model id") {
		t.Errorf("expected the invalid id to be rejected and re-prompted; output:\n%s", out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	want := "balthasar: { model: claude-x }"
	if !strings.Contains(string(got), want) {
		t.Errorf("expected %q in models: block:\n%s", want, got)
	}
}

// ---------------------------------------------------------------------------
// Case group G (tests/configure.test.ps1's ~426-548): only git.base_branch
// answered -> exactly one line differs, plus a repo init driven by the same
// answers file. Neither the wizard nor its repo flow asks a task provider key
// (nerv-task configures its providers).
// ---------------------------------------------------------------------------

func TestRun_BaseBranchChange_RepoInit(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)

	repoDir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runner := &runnertest.FakeRunner{
		Responses: map[string]runnertest.Response{
			"git -C " + repoDir + " rev-parse --show-toplevel": {Stdout: repoDir + "\n", ExitCode: 0},
		},
	}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: runner, Now: fixedNow, LookPath: lookPathNone}

	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipModels: true, NoRefresh: true}

	lines := []string{"develop2"}
	for i := 0; i < 11; i++ { // worktree..artifacts.commit: 11 more blanks
		lines = append(lines, "")
	}
	lines = append(lines,
		"",      // write confirm [Y/n] -> blank means yes
		repoDir, // repo path
		"",      // repo base branch (keep)
		"",      // repo path again -> skip
	)
	in := strings.NewReader(strings.Join(lines, "\n"))

	var out bytes.Buffer
	summary, err := wizard.Run(deps, in, &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	if !summary.Changed {
		t.Errorf("Changed = false, want true; output:\n%s", out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "base_branch: develop2") {
		t.Errorf("base_branch not updated:\n%s", got)
	}
	if diff := diffLineCount(fixtureLF, string(got)); diff != 1 {
		t.Errorf("diff line count = %d, want 1; got:\n%s", diff, got)
	}
	if n := countBackups(t, root); n < 1 {
		t.Error("expected a backup to be written")
	}

	repoConfig, err := os.ReadFile(filepath.Join(repoDir, ".ai-workflow/config.yaml"))
	if err != nil {
		t.Fatalf("repo config not written: %v", err)
	}
	if want := config.FormatProjectFile(config.ProjectValues{BaseBranch: "develop2"}); string(repoConfig) != want {
		t.Errorf("repo config =\n%s\nwant\n%s", repoConfig, want)
	}
	for _, gone := range []string{"Task providers", "Task provider for this repo", "Slash commands", "/task:*"} {
		if strings.Contains(out.String(), gone) {
			t.Errorf("output mentions %q, which belongs to nerv-task now:\n%s", gone, out.String())
		}
	}
}

// ---------------------------------------------------------------------------
// A declined write confirmation leaves the file untouched even when an
// answer actually changed a value.
// ---------------------------------------------------------------------------

func TestRun_DeclineWrite_LeavesFileUntouched(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}

	opts := skipAll()
	opts.Paths = paths

	lines := []string{"develop2"}
	for i := 0; i < 11; i++ {
		lines = append(lines, "")
	}
	lines = append(lines, "n") // decline the write

	var out bytes.Buffer
	summary, err := wizard.Run(deps, strings.NewReader(strings.Join(lines, "\n")), &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Changed {
		t.Error("Changed = true, want false (write declined)")
	}
	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != fixtureLF {
		t.Errorf("config mutated despite declined write:\n%s", got)
	}
	if !strings.Contains(out.String(), "Aborted; no changes written to user config.") {
		t.Errorf("expected the abort message; output:\n%s", out.String())
	}
}

// ---------------------------------------------------------------------------
// git.worktree_pattern menu: herdr TUI detected renders
// default/herdr-tui/custom rows in that order, the resolved rows each with
// an "e.g." example, and choosing herdr-tui (row 2) writes its resolved
// pattern.
// ---------------------------------------------------------------------------

func TestRun_WorktreePatternMenu_HerdrDetected_ChoosesHerdr(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	appData := filepath.Join(home, "appdata")
	writeHerdrConfig(t, home, appData, "[worktrees]\ndirectory = 'D:\\.worktrees'\n")
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathHerdr, Getenv: herdrGetenv(appData)}

	opts := skipAll()
	opts.Paths = paths

	lines := make([]string, 12)
	lines[2] = "2" // git.worktree_pattern menu: herdr-tui row (default=1, herdr-tui=2, custom=3)
	lines = append(lines, "y")

	var out bytes.Buffer
	summary, err := wizard.Run(deps, strings.NewReader(strings.Join(lines, "\n")), &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	if !summary.Changed {
		t.Fatalf("Changed = false, want true; output:\n%s", out.String())
	}

	output := out.String()
	wantOrder := []string{"1) default", "2) herdr-tui", "3) custom"}
	lastIdx := -1
	for _, want := range wantOrder {
		idx := strings.Index(output, want)
		if idx < 0 {
			t.Fatalf("expected %q in menu output:\n%s", want, output)
		}
		if idx < lastIdx {
			t.Fatalf("expected %q to appear after the previous row:\n%s", want, output)
		}
		lastIdx = idx
	}
	for _, want := range []string{
		"e.g. <repo-root>/.claude/worktrees/feature-tw-123-add-button",
		`e.g. D:\.worktrees\my-repo\feature-tw-123-add-button`,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("expected %q in menu output:\n%s", want, output)
		}
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	// The Windows path is escaped so the file stays valid YAML (an unescaped
	// "D:\.worktrees\..." is an invalid double-quoted scalar).
	if !strings.Contains(string(got), `worktree_pattern: "D:\\.worktrees\\{repo}\\{slug}"`) {
		t.Errorf("expected herdr pattern written:\n%s", got)
	}
	var doc struct {
		Git struct {
			WorktreePattern string `yaml:"worktree_pattern"`
		} `yaml:"git"`
	}
	if err := yaml.Unmarshal(got, &doc); err != nil {
		t.Fatalf("written config is not valid YAML: %v", err)
	}
	if want := `D:\.worktrees\{repo}\{slug}`; doc.Git.WorktreePattern != want {
		t.Errorf("worktree_pattern reads back as %q, want %q", doc.Git.WorktreePattern, want)
	}
}

// ---------------------------------------------------------------------------
// git.worktree_pattern menu: herdr absent shows only default/custom (no
// herdr row, custom shifts to "2"); choosing custom falls through to the
// free-text prompt.
// ---------------------------------------------------------------------------

func TestRun_WorktreePatternMenu_HerdrAbsent_ChoosesCustom(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}

	opts := skipAll()
	opts.Paths = paths

	lines := []string{
		"",                   // git.base_branch
		"",                   // git.worktree
		"2",                  // git.worktree_pattern menu: custom (no herdr row)
		"~/wt/{repo}/{slug}", // git.worktree_pattern custom value (CHANGED)
	}
	for i := 0; i < 9; i++ { // branch_pattern..artifacts.commit
		lines = append(lines, "")
	}
	lines = append(lines, "y")

	var out bytes.Buffer
	summary, err := wizard.Run(deps, strings.NewReader(strings.Join(lines, "\n")), &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	if !summary.Changed {
		t.Fatalf("Changed = false, want true; output:\n%s", out.String())
	}

	output := out.String()
	if strings.Contains(output, "herdr") {
		t.Errorf("expected no herdr row when herdr is absent; output:\n%s", output)
	}
	if !strings.Contains(output, "2) custom") {
		t.Errorf("expected custom to be row 2 when herdr is absent; output:\n%s", output)
	}
	if !strings.Contains(output, "Choice [1-2, blank keeps current]:") {
		t.Errorf("expected a 2-row choice prompt; output:\n%s", output)
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `worktree_pattern: "~/wt/{repo}/{slug}"`) {
		t.Errorf("expected custom pattern written:\n%s", got)
	}
}

// ---------------------------------------------------------------------------
// git.worktree_pattern menu: a blank answer keeps the current value,
// exactly like every other user-config field.
// ---------------------------------------------------------------------------

func TestRun_WorktreePatternMenu_Blank_KeepsCurrent(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}

	opts := skipAll()
	opts.Paths = paths

	lines := []string{"develop2"} // git.base_branch (CHANGED, so the run still writes)
	for i := 0; i < 11; i++ {     // git.worktree..artifacts.commit, all blank
		lines = append(lines, "")
	}
	lines = append(lines, "y")

	var out bytes.Buffer
	summary, err := wizard.Run(deps, strings.NewReader(strings.Join(lines, "\n")), &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	if !summary.Changed {
		t.Fatalf("Changed = false, want true; output:\n%s", out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `worktree_pattern: ".claude/worktrees/{slug}"`) {
		t.Errorf("expected worktree_pattern unchanged on blank:\n%s", got)
	}
}

// ---------------------------------------------------------------------------
// git.worktree_pattern menu: choosing "1" (default) writes the catalogue
// default, overwriting whatever pattern was previously configured.
// ---------------------------------------------------------------------------

func TestRun_WorktreePatternMenu_ChoosesDefault(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	customized := strings.Replace(fixtureLF,
		`worktree_pattern: ".claude/worktrees/{slug}"`,
		`worktree_pattern: ".claude/worktrees/{branch}"`, 1)
	if customized == fixtureLF {
		t.Fatal("fixture replacement did not match; fixtureLF's worktree_pattern line changed shape")
	}
	if err := os.WriteFile(filepath.Join(root, "config.yml"), []byte(customized), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := testPaths(root, home)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}

	opts := skipAll()
	opts.Paths = paths

	lines := make([]string, 12)
	lines[2] = "1" // git.worktree_pattern menu: default row
	lines = append(lines, "y")

	var out bytes.Buffer
	summary, err := wizard.Run(deps, strings.NewReader(strings.Join(lines, "\n")), &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	if !summary.Changed {
		t.Fatalf("Changed = false, want true; output:\n%s", out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `worktree_pattern: ".claude/worktrees/{slug}"`) {
		t.Errorf("expected the catalogue default to be written:\n%s", got)
	}
}

// ---------------------------------------------------------------------------
// Models section: the "magi" group keyword assigns model+effort to all
// three MAGI roles (balthasar, melchior, casper) in one answer.
// ---------------------------------------------------------------------------

func TestRun_ModelsSection_MagiGroup(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}

	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipRepos: true, NoRefresh: true}

	var out bytes.Buffer
	in := modelsInput(&out,
		"magi", // role group
		"2",    // model choice: opus
		"3",    // effort choice: high
		"done", // finish the role loop
		"y",    // write confirm
	)
	summary, err := wizard.Run(deps, in, &out, opts)
	if err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	if !summary.Changed {
		t.Fatalf("Changed = false, want true; output:\n%s", out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range config.Roles().Groups["magi"] {
		want := role + ": { model: opus, effort: high }"
		if !strings.Contains(string(got), want) {
			t.Errorf("expected %q in models: block:\n%s", want, got)
		}
	}
}

// modelsOffer is the prompt that opens the models section.
const modelsOffer = "Configure per-role model and effort now?"

// maxBlankAnswers bounds how many blank answers modelsInput gives before the
// models offer appears, so a missing or renamed offer fails the test at once
// instead of feeding blank lines until the go test timeout.
const maxBlankAnswers = 200

// modelsInput scripts the answers that reach the models section by its own
// prompt instead of counting the earlier ones: it answers every prompt with
// a blank line until out shows the models offer, then answers "y" to it and
// feeds the given answers, one line per read, before reporting EOF. out must
// be the buffer the wizard writes to. The wizard's scanner reads one line at
// a time, so out always holds the prompt it is answering when Read runs.
func modelsInput(out *bytes.Buffer, answers ...string) io.Reader {
	queue := append([]string{"y"}, answers...)
	blanks := 0
	return readerFunc(func(p []byte) (int, error) {
		line := ""
		if !strings.Contains(out.String(), modelsOffer) {
			if blanks == maxBlankAnswers {
				return 0, fmt.Errorf("models offer %q never appeared after %d blank answers", modelsOffer, maxBlankAnswers)
			}
			blanks++
		} else {
			if len(queue) == 0 {
				return 0, io.EOF
			}
			line, queue = queue[0], queue[1:]
		}
		return copy(p, line+"\n"), nil
	})
}

func TestModelsInput_FailsWhenTheOfferNeverAppears(t *testing.T) {
	var out bytes.Buffer
	in := modelsInput(&out)
	buf := make([]byte, 64)
	for i := 0; i < maxBlankAnswers; i++ {
		if _, err := in.Read(buf); err != nil {
			t.Fatalf("read %d: unexpected error %v", i, err)
		}
	}
	if _, err := in.Read(buf); err == nil || !strings.Contains(err.Error(), "never appeared") {
		t.Fatalf("read past the bound: error = %v, want one naming the missing offer", err)
	}
}

// promptAnswer answers the first prompt whose text contains prompt.
type promptAnswer struct {
	prompt, answer string
}

// promptInput scripts answers by prompt text instead of by position: each
// read looks at the output written since the previous read, gives the next
// pending answer once its prompt appears there, and answers blank
// otherwise. It reports EOF once every answer was given, and fails after
// maxBlankAnswers blank answers in a row so a missing prompt cannot hang the
// test. out must be the buffer the wizard writes to.
func promptInput(out *bytes.Buffer, answers []promptAnswer) io.Reader {
	seen, blanks := 0, 0
	return readerFunc(func(p []byte) (int, error) {
		if len(answers) == 0 {
			return 0, io.EOF
		}
		fresh := out.String()[seen:]
		seen = out.Len()
		line := ""
		if strings.Contains(fresh, answers[0].prompt) {
			line, answers, blanks = answers[0].answer, answers[1:], 0
		} else {
			if blanks == maxBlankAnswers {
				return 0, fmt.Errorf("prompt %q never appeared after %d blank answers", answers[0].prompt, maxBlankAnswers)
			}
			blanks++
		}
		return copy(p, line+"\n"), nil
	})
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

var tableRowRe = regexp.MustCompile(`^\s*\d+\) ([a-z-]+) `)

// phaseLine returns the first output line after "Phases:" that contains needle.
func phaseLine(out, needle string) string {
	_, after, _ := strings.Cut(out, "Phases:")
	return lineWith(after, needle)
}

// runeIndex is strings.Index counted in runes (terminal columns for the
// table's text), or -1 when sub is absent.
func runeIndex(s, sub string) int {
	i := strings.Index(s, sub)
	if i < 0 {
		return -1
	}
	return utf8.RuneCountInString(s[:i])
}

func lineWith(out, needle string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, needle) {
			return l
		}
	}
	return ""
}

// The models table says what each role does and which gentle-ai phase it
// matches, and a legend explains the group shortcuts before the prompt.
func TestRun_ModelsSection_TableShowsPurposeEquivalentAndGroupLegend(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}
	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipRepos: true, NoRefresh: true}

	var out bytes.Buffer
	if _, err := wizard.Run(deps, modelsInput(&out, "done"), &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	got := out.String()

	header := lineWith(got, "ROLE ")
	for _, col := range []string{"NAME", "WHAT IT DOES", "GENTLE-AI"} {
		if !strings.Contains(header, col) {
			t.Errorf("table header %q lacks column %q", header, col)
		}
	}
	if row := lineWith(got, ") balthasar"); !strings.Contains(row, "readability audit") || !strings.HasSuffix(strings.TrimSpace(row), "jd-judge-a, review-readability") {
		t.Errorf("balthasar row = %q, want purpose and jd-judge-a, review-readability", row)
	}
	if row := lineWith(got, ") casper"); !strings.Contains(row, "process and documentation") || !strings.HasSuffix(strings.TrimSpace(row), "-") {
		t.Errorf("casper row = %q, want purpose and a '-' equivalent", row)
	}
	for _, removed := range []string{"kaji-security", "kaji-coverage", "kaji-resilience", "kaji-refuter"} {
		if strings.Contains(got, ") "+removed) {
			t.Errorf("models table still lists the removed %s role", removed)
		}
	}
	if row := lineWith(got, ") gendo"); !strings.Contains(row, "resilience") || !strings.HasSuffix(strings.TrimSpace(row), "review-reliability, review-resilience") {
		t.Errorf("gendo row = %q, want purpose and review-reliability, review-resilience", row)
	}
	if row := lineWith(got, ") fuyutsuki"); !strings.Contains(row, "refutes severe audit findings") || !strings.HasSuffix(strings.TrimSpace(row), "review-refuter") {
		t.Errorf("fuyutsuki row = %q, want purpose and review-refuter", row)
	}
	if row := lineWith(got, ") kaworu"); !strings.Contains(row, "writes the failing tests first") || strings.Contains(row, "sdd-") || !strings.HasSuffix(strings.TrimSpace(row), "jd-fix-agent") {
		t.Errorf("kaworu row = %q, want purpose and jd-fix-agent", row)
	}
	if row := lineWith(got, ") melchior"); !strings.HasSuffix(strings.TrimSpace(row), "jd-judge-b, review-risk") {
		t.Errorf("melchior row = %q, want both equivalents joined", row)
	}
	// Every display name and purpose starts under its header and is printed
	// whole, whatever the fixture's model and source widths are. Columns are
	// counted in runes: display names such as "Kōzō Fuyutsuki" hold
	// multi-byte letters that still take one terminal column each.
	nameCol := runeIndex(header, "NAME")
	purposeCol, equivalentCol := runeIndex(header, "WHAT IT DOES"), runeIndex(header, "GENTLE-AI")
	if nameCol < 0 || purposeCol <= nameCol || equivalentCol <= purposeCol {
		t.Fatalf("table header %q: NAME at %d, WHAT IT DOES at %d, GENTLE-AI at %d", header, nameCol, purposeCol, equivalentCol)
	}
	info := config.Roles().Info
	checked := 0
	for _, l := range strings.Split(got, "\n") {
		m := tableRowRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		role, ok := info[m[1]]
		if !ok {
			continue // a numbered row of another menu
		}
		checked++
		if runeIndex(l, role.DisplayName) != nameCol {
			t.Errorf("%s display name %q not aligned under NAME (col %d): %q", m[1], role.DisplayName, nameCol, l)
		}
		purpose := role.Purpose
		if runeIndex(l, purpose) != purposeCol {
			t.Errorf("%s purpose not aligned under WHAT IT DOES (col %d): %q", m[1], purposeCol, l)
		}
		runes := []rune(l)
		if len(runes) < equivalentCol || strings.TrimSpace(string(runes[purposeCol:equivalentCol])) != purpose {
			t.Errorf("%s purpose cut off or GENTLE-AI misaligned (col %d): %q", m[1], equivalentCol, l)
		}
	}
	if want := len(config.Roles().AllRoles); checked != want {
		t.Errorf("alignment checked %d table rows, want one per role (%d)", checked, want)
	}
	for group, desc := range config.Roles().GroupDescriptions {
		if !strings.Contains(got, group+" = "+desc) {
			t.Errorf("group legend lacks %q", group+" = "+desc)
		}
	}
	if legend, prompt := strings.Index(got, "magi = "), strings.Index(got, "Role (name, number"); legend < 0 || legend > prompt {
		t.Errorf("group legend must precede the role prompt (legend at %d, prompt at %d)", legend, prompt)
	}
}

// For a single role, the phase picker lists the role's gentle-ai equivalent
// first and marks it; picking it writes from:<phase>.
func TestRun_ModelsSection_PhasePickerListsEquivalentFirst(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	state := `{"claude_phase_assignments":{"jd-judge-a":{"model":"opus","effort":"high"},"jd-judge-b":{"model":"sonnet","effort":"medium"}}}`
	if err := os.MkdirAll(filepath.Dir(paths.State), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.State, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}
	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipRepos: true, NoRefresh: true}

	var out bytes.Buffer
	in := modelsInput(&out, "balthasar", "7", "1", "", "done", "y")
	if _, err := wizard.Run(deps, in, &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}

	if first := phaseLine(out.String(), "  1) "); !strings.Contains(first, "jd-judge-a") || !strings.Contains(first, "(equivalent)") {
		t.Errorf("first phase = %q, want jd-judge-a marked (equivalent)", first)
	}
	if second := phaseLine(out.String(), "  2) "); !strings.Contains(second, "jd-judge-b") || strings.Contains(second, "(equivalent)") {
		t.Errorf("second phase = %q, want jd-judge-b unmarked", second)
	}
	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if want := "balthasar: { from: jd-judge-a }"; !strings.Contains(string(got), want) {
		t.Errorf("expected %q in models: block:\n%s", want, got)
	}
}

// The wizard accepts the retired role and group names (melchor, kaji-audit,
// kaji-passes) as aliases, shows a legacy override on the renamed role's row,
// and writes the new role ID only.
func TestRun_ModelsSection_AcceptsLegacyNamesAndWritesNewIDs(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	paths := testPaths(root, home)
	legacy := "enabled: true\nmodels:\n  melchor: { model: haiku }\n  kaji-audit: { model: haiku }\n"
	if err := os.WriteFile(paths.Config, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}
	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipRepos: true, NoRefresh: true}

	var out bytes.Buffer
	in := modelsInput(&out, "reset kaji-passes", "melchor", "2", "3", "done", "y")
	if _, err := wizard.Run(deps, in, &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}

	if row := lineWith(out.String(), ") melchior"); !strings.Contains(row, "haiku") || !strings.Contains(row, "override") {
		t.Errorf("melchior row = %q, want the legacy melchor override (haiku, override)", row)
	}
	if strings.Contains(out.String(), "Unknown role/group/number") {
		t.Errorf("a legacy name was rejected:\n%s", out.String())
	}
	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if want := "melchior: { model: opus, effort: high }"; !strings.Contains(string(got), want) {
		t.Errorf("expected %q in models: block:\n%s", want, got)
	}
	for _, key := range []string{"melchor:", "kaji-audit:", "gendo:", "kaji:"} {
		if strings.Contains(string(got), "  "+key) {
			t.Errorf("models: block still holds %q after the reset and rewrite:\n%s", key, got)
		}
	}
}

// A role whose gentle-ai equivalent is a native review agent (not a
// claude_phase_assignments key) gets no phase hint: even when that agent's
// name is a state key, nothing is marked (equivalent) and the phases stay in
// sorted order instead of listing it first.
func TestRun_ModelsSection_PhasePickerMarksNothingForReviewAgentEquivalent(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	// review-reliability is present as a key so that a hint driven by the
	// equivalent (instead of FromPhase) would surface it first and marked.
	state := `{"claude_phase_assignments":{"jd-judge-a":{"model":"opus","effort":"high"},"jd-judge-b":{"model":"sonnet","effort":"medium"},"review-reliability":{"model":"haiku","effort":"low"}}}`
	if err := os.MkdirAll(filepath.Dir(paths.State), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.State, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}
	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipRepos: true, NoRefresh: true}

	var out bytes.Buffer
	in := modelsInput(&out, "gendo", "7", "1", "", "done", "y")
	if _, err := wizard.Run(deps, in, &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}

	_, picker, found := strings.Cut(out.String(), "Phases:")
	if !found {
		t.Fatalf("phase picker not shown; output:\n%s", out.String())
	}
	if strings.Contains(picker, "(equivalent)") {
		t.Errorf("phase picker marks an equivalent for gendo:\n%s", picker)
	}
	if first := phaseLine(out.String(), "  1) "); !strings.Contains(first, "jd-judge-a") {
		t.Errorf("first phase = %q, want jd-judge-a (sorted order, no hint)", first)
	}
}

// A gentle-ai major other than 4 is warned about in the prerequisites
// block, and the warning names the required major.
func TestRun_Prerequisites_UnsupportedMajorWarnsAndNamesSupportedMajors(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	runner := &runnertest.FakeRunner{Responses: map[string]runnertest.Response{
		"gentle-ai --version": {Stdout: "gentle-ai version 2.9.0\n"},
	}}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: runner, Now: fixedNow, LookPath: lookPathNone}
	opts := wizard.Options{Paths: testPaths(root, home), SkipSkills: true, SkipRepos: true, SkipModels: true, NoRefresh: true}

	var out bytes.Buffer
	_, _ = wizard.Run(deps, strings.NewReader(""), &out, opts) // EOF aborts after the prerequisites block

	if line := lineWith(out.String(), "gentle-ai      :"); !strings.Contains(line, "2.9.0") || !strings.Contains(line, "WARNING: NERV requires gentle-ai 4.x") {
		t.Errorf("gentle-ai line = %q, want a warning naming gentle-ai 4.x; output:\n%s", line, out.String())
	}
}

// mutatingCalls filters out the informational "gentle-ai --version"
// prerequisites check (printPrerequisites runs it unconditionally, before
// any prompt, and it never mutates anything) so EOF-abort tests can
// assert on the calls the 2026-09-29 incident actually cared about:
// `claude plugin uninstall/install` and `npx skills add -g`.
func mutatingCalls(calls []runnertest.Call) []runnertest.Call {
	var out []runnertest.Call
	for _, c := range calls {
		if c.Name == "gentle-ai" {
			continue
		}
		out = append(out, c)
	}
	return out
}

// diffLineCount counts differing lines between a and b (positionally, like
// tests/configure.test.ps1's own e2e diff assertions).
func diffLineCount(a, b string) int {
	aLines := strings.Split(a, "\n")
	bLines := strings.Split(b, "\n")
	max := len(aLines)
	if len(bLines) > max {
		max = len(bLines)
	}
	diff := 0
	for i := 0; i < max; i++ {
		var al, bl string
		if i < len(aLines) {
			al = aLines[i]
		}
		if i < len(bLines) {
			bl = bLines[i]
		}
		if al != bl {
			diff++
		}
	}
	return diff
}

// ---------------------------------------------------------------------------
// S7: a tasks: block written by an earlier release (a removed provider's
// sub-blocks included) is not core's: the user-config and models writes keep
// every one of its bytes.
// ---------------------------------------------------------------------------

const legacyProviderLines = "" +
	"    # legacy stubs, kept by hand\n" +
	"    github-projects: { task_ref_prefix: gh, owner: \"\", project_number: 0 }    # later\n" +
	"    jira: { task_ref_prefix: jira, site: \"\", project_key: \"\" }               # later\n"

func legacyFixture() string {
	const anchor = "artifacts:\n"
	return strings.Replace(fixtureLF, anchor, legacyProviderLines+anchor, 1)
}

func tasksBlockOf(t *testing.T, text string) string {
	t.Helper()
	block, found := config.Parse(text).Block("tasks")
	if !found {
		t.Fatalf("no tasks: block in:\n%s", text)
	}
	return block
}

func TestRun_UserConfigWrite_KeepsTasksBlock(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	paths := testPaths(root, home)
	fixture := legacyFixture()
	if err := os.WriteFile(paths.Config, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}
	opts := skipAll()
	opts.Paths = paths

	var out bytes.Buffer
	in := promptInput(&out, []promptAnswer{
		{prompt: "Base branch", answer: "develop2"},
		{prompt: "Write to ", answer: "y"},
	})
	if _, err := wizard.Run(deps, in, &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if diff := diffLineCount(fixture, string(got)); diff != 1 || !strings.Contains(string(got), "base_branch: develop2") {
		t.Errorf("want only base_branch changed (diff %d):\n%s", diff, got)
	}
	if tasksBlockOf(t, string(got)) != tasksBlockOf(t, fixture) {
		t.Errorf("tasks: block changed:\n%s", got)
	}
}

func TestRun_ModelsSection_KeepsTasksBlock(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	paths := testPaths(root, home)
	fixture := legacyFixture()
	if err := os.WriteFile(paths.Config, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}
	opts := wizard.Options{Paths: paths, SkipSkills: true, SkipRepos: true, NoRefresh: true}

	var out bytes.Buffer
	in := modelsInput(&out, "magi", "2", "3", "done", "y")
	if _, err := wizard.Run(deps, in, &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "models:") {
		t.Fatalf("the models write did not happen:\n%s", got)
	}
	if tasksBlockOf(t, string(got)) != tasksBlockOf(t, fixture) {
		t.Errorf("tasks: block changed by the models write:\n%s", got)
	}
}

// Every question carries its help, indented, right before it; without
// Color the output has no escape sequences.
func TestRun_HelpPrecedesEachQuestionWithoutColor(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}
	opts := skipAll()
	opts.Paths = testPaths(root, home)

	var out bytes.Buffer
	if _, err := wizard.Run(deps, strings.NewReader(strings.Repeat("\n", 12)), &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	text := out.String()
	for _, q := range []struct{ help, prompt string }{
		{"  " + firstLine(config.KeyHelp("git.base_branch")), "Base branch ["},
		{"  " + firstLine(config.KeyHelp("git.worktree")), "Worktree policy (ask|always|never)"},
		{"  " + firstLine(config.KeyHelp("critical_paths")), "Critical paths (comma-separated)"},
		{"  " + firstLine(config.KeyHelp("artifacts.commit")), "Artifacts commit policy"},
	} {
		h, p := strings.Index(text, q.help), strings.Index(text, q.prompt)
		if h < 0 || p < 0 || h > p {
			t.Errorf("help %q not right before %q:\n%s", q.help, q.prompt, text)
		}
	}
	if strings.Contains(text, "\x1b[") {
		t.Errorf("escape sequences without Color:\n%q", text)
	}
}

// With Color, section headers and question labels are bold and the help
// is dimmed.
func TestRun_ColorStylesHeadersLabelsAndHelp(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathNone}
	opts := skipAll()
	opts.Paths = testPaths(root, home)
	opts.Color = true

	var out bytes.Buffer
	if _, err := wizard.Run(deps, strings.NewReader(strings.Repeat("\n", 12)), &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}
	text := out.String()
	for _, want := range []string{
		"\x1b[1;36m--- User config ---\x1b[0m",
		"\x1b[1mWorktree policy\x1b[0m",
		"  \x1b[90m" + firstLine(config.KeyHelp("git.worktree")) + "\x1b[0m",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%q", want, text)
		}
	}
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }

// ---------------------------------------------------------------------------
// git.worktree_pattern menu: herdr TUI and herdr-app both detected render
// default/herdr-tui/herdr-app/custom in that order; choosing herdr-app
// (row 3) writes the pattern built from herdr-app's own settings.json.
// ---------------------------------------------------------------------------

func TestRun_WorktreePatternMenu_BothHerdrsDetected_ChoosesHerdrApp(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	appData := filepath.Join(home, "appdata")
	writeHerdrConfig(t, home, appData, "[worktrees]\ndirectory = '/tui/wt'\n")
	writeHerdrAppSettings(t, home, `{"worktrees":{"directory":"/app/wt"}}`)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathHerdrBoth, Getenv: herdrGetenv(appData)}

	opts := skipAll()
	opts.Paths = paths

	lines := make([]string, 12)
	lines[2] = "3" // git.worktree_pattern menu: herdr-app row
	lines = append(lines, "y")

	var out bytes.Buffer
	if _, err := wizard.Run(deps, strings.NewReader(strings.Join(lines, "\n")), &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}

	output := out.String()
	lastIdx := -1
	for _, want := range []string{"1) default", "2) herdr-tui", "3) herdr-app", "4) custom"} {
		idx := strings.Index(output, want)
		if idx < 0 || idx < lastIdx {
			t.Fatalf("expected %q in menu order:\n%s", want, output)
		}
		lastIdx = idx
	}
	for _, want := range []string{
		"e.g. /tui/wt/my-repo/feature-tw-123-add-button",
		"e.g. /app/wt/my-repo/feature-tw-123-add-button",
		"Choice [1-4, blank keeps current]:",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("expected %q in menu output:\n%s", want, output)
		}
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `worktree_pattern: "/app/wt/{repo}/{slug}"`) {
		t.Errorf("expected herdr-app pattern written:\n%s", got)
	}
}

// ---------------------------------------------------------------------------
// git.worktree_pattern menu: only herdr-app detected shows
// default/herdr-app/custom, with no herdr-tui row.
// ---------------------------------------------------------------------------

func TestRun_WorktreePatternMenu_OnlyHerdrAppDetected_NoTuiRow(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFixture(t, filepath.Join(root, "config.yml"))
	paths := testPaths(root, home)
	writeHerdrAppSettings(t, home, `{"worktrees":{"directory":"/app/wt"}}`)
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: noRunner(), Now: fixedNow, LookPath: lookPathHerdrApp}

	opts := skipAll()
	opts.Paths = paths

	lines := make([]string, 12)
	lines[2] = "2" // git.worktree_pattern menu: herdr-app row
	lines = append(lines, "y")

	var out bytes.Buffer
	if _, err := wizard.Run(deps, strings.NewReader(strings.Join(lines, "\n")), &out, opts); err != nil {
		t.Fatalf("Run() error = %v; output:\n%s", err, out.String())
	}

	output := out.String()
	if strings.Contains(output, "herdr-tui") {
		t.Errorf("expected no herdr-tui row when only herdr-app is installed:\n%s", output)
	}
	for _, want := range []string{"2) herdr-app", "3) custom", "Choice [1-3, blank keeps current]:"} {
		if !strings.Contains(output, want) {
			t.Errorf("expected %q in menu output:\n%s", want, output)
		}
	}

	got, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `worktree_pattern: "/app/wt/{repo}/{slug}"`) {
		t.Errorf("expected herdr-app pattern written:\n%s", got)
	}
}
