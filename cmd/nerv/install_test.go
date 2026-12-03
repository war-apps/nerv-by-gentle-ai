package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	nerv "github.com/war-apps/nerv-by-gentle-ai"
	"github.com/war-apps/nerv-by-gentle-ai/internal/version"
	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"
)

func baseInstallRunner() *runnertest.FakeRunner {
	return &runnertest.FakeRunner{
		Responses: map[string]runnertest.Response{
			"gentle-ai --version":               {Stdout: "gentle-ai version 5.0.0\n", ExitCode: 0},
			"claude plugin uninstall nerv@nerv": {Stdout: "uninstalled\n", ExitCode: 0},
			"claude plugin install nerv@nerv":   {Stdout: "installed\n", ExitCode: 0},
			"engram projects list":              {Stdout: "nerv\n", ExitCode: 0},
		},
	}
}

func seedInstalledPluginsForCLI(t *testing.T, home string) {
	t.Helper()
	pv, err := version.PluginVersion(nerv.PluginFS())
	if err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(home, ".claude", "plugins", "cache", "nerv", "nerv", pv, "agents")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	installedPath := filepath.Join(home, ".claude", "plugins", "installed_plugins.json")
	if err := os.MkdirAll(filepath.Dir(installedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"plugins":{"nerv@nerv":[{"installPath":"` + filepath.ToSlash(cacheDir) + `","version":"` + pv + `"}]}}`
	if err := os.WriteFile(installedPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunInstall_HappyPath_Exits0(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = baseInstallRunner()

	code := run([]string{"install", "--no-skills", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Restart Claude Code") {
		t.Error("expected the restart hint on stdout")
	}
}

func TestRunInstall_RequireGentleAIMissing_Exits1(t *testing.T) {
	home := t.TempDir()
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = &runnertest.FakeRunner{Default: runnertest.Response{Err: errors.New("not found")}}

	code := run([]string{"install", "--require-gentle-ai", "--no-skills", "--no-configure"}, &stdout, &stderr, opts)

	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stdout:\n%s", code, stdout.String())
	}
}

func TestRunUninstall_HappyPath_Exits0(t *testing.T) {
	home := t.TempDir()
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = &runnertest.FakeRunner{
		Responses: map[string]runnertest.Response{
			"claude plugin uninstall nerv@nerv": {Stderr: "not installed\n", ExitCode: 1},
		},
	}

	code := run([]string{"uninstall"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
}

// ---------------------------------------------------------------------------
// nerv install ends by running the wizard unless --no-configure or stdin is
// not a terminal.
// ---------------------------------------------------------------------------

func TestRunInstall_Terminal_NoNoConfigure_RunsWizard(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.IsTerminal = func() bool { return true }
	opts.Runner = baseInstallRunner()
	// Real blank lines (not an exhausted reader — see wizard.ErrInputClosed)
	// for every prompt the full wizard asks, so every value keeps its
	// default/no-op answer instead of the wizard aborting on EOF.
	opts.Stdin = strings.NewReader(strings.Repeat("\n", 60))

	code := run([]string{"install", "--no-skills"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "NERV Setup Wizard") {
		t.Errorf("expected the wizard to run, got:\n%s", stdout.String())
	}
}

func TestRunInstall_NotATerminal_NoNoConfigure_PrintsHintNotWizard(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = baseInstallRunner()

	code := run([]string{"install", "--no-skills"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), "NERV Setup Wizard") {
		t.Error("expected the wizard NOT to run when stdin is not a terminal")
	}
	if !strings.Contains(stdout.String(), "Run `nerv configure`") {
		t.Errorf("expected the configure hint, got:\n%s", stdout.String())
	}
}

func TestRunInstall_NoConfigure_SkipsHintAndWizard(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.IsTerminal = func() bool { return true }
	opts.Runner = baseInstallRunner()

	code := run([]string{"install", "--no-skills", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), "NERV Setup Wizard") || strings.Contains(stdout.String(), "nerv configure") {
		t.Errorf("expected neither the wizard nor the hint, got:\n%s", stdout.String())
	}
}

func TestRunApplyModels_MissingCache_Exits0WithWarning(t *testing.T) {
	home := t.TempDir()
	var stdout, stderr bytes.Buffer

	code := run([]string{"apply-models"}, &stdout, &stderr, testOptions(home))

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "not found") {
		t.Errorf("expected a warning about the missing cache dir, got:\n%s", stdout.String())
	}
}

// ---------------------------------------------------------------------------
// P3.1.3: "--home"/"--settings" are no longer public flags on install,
// uninstall, or apply-models — same rationale as configure's own
// TestRunConfigure_HomeFlag_NoLongerAccepted.
// ---------------------------------------------------------------------------

func TestRunInstall_HomeAndSettingsFlags_NoLongerAccepted(t *testing.T) {
	home := t.TempDir()
	var stdout, stderr bytes.Buffer

	code := run([]string{"install", "--home", home, "--no-skills", "--no-configure"}, &stdout, &stderr, testOptions(home))

	if code != 2 {
		t.Fatalf("exit code = %d, want 2 (a rejected unknown flag); stdout=%q", code, stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"install", "--settings", filepath.Join(home, "settings.json"), "--no-skills", "--no-configure"}, &stdout, &stderr, testOptions(home))

	if code != 2 {
		t.Fatalf("exit code = %d, want 2 (a rejected unknown flag); stdout=%q", code, stdout.String())
	}
}

func TestRunUninstall_HomeFlag_NoLongerAccepted(t *testing.T) {
	home := t.TempDir()
	var stdout, stderr bytes.Buffer

	code := run([]string{"uninstall", "--home", home}, &stdout, &stderr, testOptions(home))

	if code != 2 {
		t.Fatalf("exit code = %d, want 2 (a rejected unknown flag); stdout=%q", code, stdout.String())
	}
}

func TestRunApplyModels_HomeFlag_NoLongerAccepted(t *testing.T) {
	home := t.TempDir()
	var stdout, stderr bytes.Buffer

	code := run([]string{"apply-models", "--home", home}, &stdout, &stderr, testOptions(home))

	if code != 2 {
		t.Fatalf("exit code = %d, want 2 (a rejected unknown flag); stdout=%q", code, stdout.String())
	}
}

// ---------------------------------------------------------------------------
// The skills step asks before the gentle-ai sync, only in a terminal.
// ---------------------------------------------------------------------------

func TestRunInstall_SkillsStep_Terminal_ConfirmYes_RunsSync(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	runner := baseInstallRunner()
	opts.Runner = runner
	opts.IsTerminal = func() bool { return true }
	opts.Stdin = strings.NewReader("y\n")

	// Not about the ecosystem-tools step: --no-tools keeps its [y/N]
	// prompt from eating the single "y\n" answer meant for the skills
	// sync confirm below.
	code := run([]string{"install", "--no-configure", "--no-tools"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if n := countSyncCalls(runner); n != 1 {
		t.Errorf("sync ran %d times, want once; stdout:\n%s", n, stdout.String())
	}
	if !strings.Contains(stdout.String(), "managed files") {
		t.Errorf("stdout lacks the prompt warning about managed files:\n%s", stdout.String())
	}
}

func TestRunInstall_SkillsStep_Terminal_ConfirmNo_SkipsSync(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	runner := baseInstallRunner()
	opts.Runner = runner
	opts.IsTerminal = func() bool { return true }
	opts.Stdin = strings.NewReader("\n")

	code := run([]string{"install", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if n := countSyncCalls(runner); n != 0 {
		t.Errorf("sync ran %d times, want 0", n)
	}
	if !strings.Contains(stdout.String(), "gentle-ai sync skipped") || !strings.Contains(stdout.String(), "Remedy: run 'gentle-ai install'") {
		t.Errorf("stdout lacks the skipped line or the remedy:\n%s", stdout.String())
	}
}

func TestRunInstall_SkillsStep_NotATerminal_NoPromptNoSync(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	runner := baseInstallRunner()
	opts.Runner = runner

	code := run([]string{"install", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if n := countSyncCalls(runner); n != 0 {
		t.Errorf("sync ran %d times without a terminal, want 0", n)
	}
	if strings.Contains(stdout.String(), "managed files") || strings.Contains(stdout.String(), "gentle-ai sync skipped") {
		t.Errorf("stdout has a prompt or skipped line without a terminal:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Remedy: run 'gentle-ai install'") {
		t.Errorf("stdout lacks the remedy:\n%s", stdout.String())
	}
}

// S7: on a terminal, nerv install asks before deleting the old /task:*
// copies and deletes them on yes; elsewhere it only reports them.
func TestRunInstall_LegacyCommands_AskOnTerminalReportOtherwise(t *testing.T) {
	for _, terminal := range []bool{true, false} {
		home := t.TempDir()
		seedInstalledPluginsForCLI(t, home)
		dir := filepath.Join(home, ".claude", "commands", "task")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		copyPath := filepath.Join(dir, "start.md")
		if err := os.WriteFile(copyPath, []byte("old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		opts := testOptions(home)
		opts.Runner = baseInstallRunner()
		opts.IsTerminal = func() bool { return terminal }
		opts.Stdin = strings.NewReader("y\n")

		var stdout, stderr bytes.Buffer
		// Not about the ecosystem-tools step: --no-tools keeps its [y/N]
		// prompt from eating the single "y\n" answer meant for the legacy
		// commands removal confirm below.
		if code := run([]string{"install", "--no-skills", "--no-configure", "--no-tools"}, &stdout, &stderr, opts); code != 0 {
			t.Fatalf("terminal=%v: exit code = %d, want 0; stdout:\n%s", terminal, code, stdout.String())
		}
		_, statErr := os.Stat(copyPath)
		asked := strings.Contains(stdout.String(), "Remove these 1 old copies? [y/N]")
		if terminal && (!asked || !os.IsNotExist(statErr)) {
			t.Errorf("terminal: asked=%v, copy still there=%v; stdout:\n%s", asked, statErr == nil, stdout.String())
		}
		if !terminal && (asked || statErr != nil || !strings.Contains(stdout.String(), "can be removed")) {
			t.Errorf("not a terminal: asked=%v, stat=%v; stdout:\n%s", asked, statErr, stdout.String())
		}
	}
}

// ---------------------------------------------------------------------------
// S4: nerv install upgrades gentle-ai to its newest 4.x release before
// laying NERV's own files over it (the gentle-ai sync in that upgrade step
// rewrites gentle-ai's managed files).
// ---------------------------------------------------------------------------

// gentleAIReleaseServer serves gentle-ai's "latest release" lookup
// (GitHub's API shape) with tag; an empty tag serves 404, simulating a
// failed lookup.
func gentleAIReleaseServer(t *testing.T, tag string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tag == "" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"tag_name": %q}`, tag)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// gentleAIRunBinaryRecorder records every "gentle-ai" run (nerv install's
// own install/materialize runs go through opts.Runner, never RunBinary).
func gentleAIRunBinaryRecorder() (func(context.Context, string, []string, io.Writer, io.Writer) (int, error), *[]string) {
	var calls []string
	run := func(_ context.Context, bin string, args []string, _, _ io.Writer) (int, error) {
		if bin == "gentle-ai" {
			calls = append(calls, strings.Join(args, " "))
		}
		return 0, nil
	}
	return run, &calls
}

func TestRunInstall_UpgradesGentleAIBeforeLayingFiles(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = baseInstallRunner() // gentle-ai --version -> 5.0.0
	srv := gentleAIReleaseServer(t, "v5.1.0")
	opts.HTTPClient = srv.Client()
	opts.GentleAIAPIBase = srv.URL
	runBinary, gentleCalls := gentleAIRunBinaryRecorder()
	opts.RunBinary = runBinary

	code := run([]string{"install", "--no-skills", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	want := []string{"upgrade gentle-ai", "sync"}
	if !reflect.DeepEqual(*gentleCalls, want) {
		t.Errorf("gentle-ai runs = %v, want %v", *gentleCalls, want)
	}
	out := stdout.String()
	gi := strings.Index(out, "Upgrading gentle-ai to v5.1.0")
	pi := strings.Index(out, "Plugin materialized")
	if gi < 0 || pi < 0 || gi > pi {
		t.Errorf("gentle-ai was not upgraded before materializing NERV's files:\n%s", out)
	}
}

func TestRunInstall_GentleAIUpgradeFailure_WarnsAndContinues(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = baseInstallRunner()
	srv := gentleAIReleaseServer(t, "") // the release lookup 404s
	opts.HTTPClient = srv.Client()
	opts.GentleAIAPIBase = srv.URL

	code := run([]string{"install", "--no-skills", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (a failed lookup is only a warning); stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Warning: gentle-ai:") {
		t.Errorf("stdout lacks the gentle-ai warning:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Restart Claude Code") {
		t.Errorf("install did not continue to completion:\n%s", stdout.String())
	}
}

func TestRunInstall_GentleAINewMajor_NotUpgraded(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = baseInstallRunner() // 5.0.0
	srv := gentleAIReleaseServer(t, "v6.0.0")
	opts.HTTPClient = srv.Client()
	opts.GentleAIAPIBase = srv.URL
	runBinary, gentleCalls := gentleAIRunBinaryRecorder()
	opts.RunBinary = runBinary

	code := run([]string{"install", "--no-skills", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if len(*gentleCalls) != 0 {
		t.Errorf("gentle-ai runs = %v, want none", *gentleCalls)
	}
	if !strings.Contains(stdout.String(), "is a new major version") {
		t.Errorf("stdout lacks the new-major message:\n%s", stdout.String())
	}
}

// An older gentle-ai major is upgraded across majors and synced before
// NERV's files are laid; the preflight then sees 5.x and prints no hint.
func TestRunInstall_GentleAIOlderMajor_UpgradedAcrossMajor(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	runner := baseInstallRunner()
	runner.Responses["gentle-ai --version"] = runnertest.Response{Stdout: "gentle-ai version 4.6.0\n"}
	opts.Runner = runner
	srv := gentleAIReleaseServer(t, "v5.1.0")
	opts.HTTPClient = srv.Client()
	opts.GentleAIAPIBase = srv.URL
	record, gentleCalls := gentleAIRunBinaryRecorder()
	opts.RunBinary = func(ctx context.Context, bin string, args []string, out, errOut io.Writer) (int, error) {
		if bin == "gentle-ai" && strings.Join(args, " ") == "upgrade gentle-ai" {
			runner.Responses["gentle-ai --version"] = runnertest.Response{Stdout: "gentle-ai version 5.1.0\n"}
		}
		return record(ctx, bin, args, out, errOut)
	}

	code := run([]string{"install", "--no-skills", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if want := []string{"upgrade gentle-ai", "sync"}; !reflect.DeepEqual(*gentleCalls, want) {
		t.Errorf("gentle-ai runs = %v, want %v", *gentleCalls, want)
	}
	if strings.Contains(stdout.String(), "go install github.com/gentleman-programming/gentle-ai/v5") {
		t.Errorf("hint printed although gentle-ai reached 5.x:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "gentle-ai version : 5.1.0") {
		t.Errorf("preflight does not report the upgraded gentle-ai:\n%s", stdout.String())
	}
}

// An upgrade that leaves gentle-ai on the older major is not synced, and the
// preflight prints the manual upgrade command exactly once.
func TestRunInstall_GentleAIOlderMajor_UpgradeDidNotTake(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = baseInstallRunner()
	opts.Runner.(*runnertest.FakeRunner).Responses["gentle-ai --version"] = runnertest.Response{Stdout: "gentle-ai version 4.6.0\n"}
	srv := gentleAIReleaseServer(t, "v5.1.0")
	opts.HTTPClient = srv.Client()
	opts.GentleAIAPIBase = srv.URL
	runBinary, gentleCalls := gentleAIRunBinaryRecorder()
	opts.RunBinary = runBinary

	code := run([]string{"install", "--no-skills", "--no-configure"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if want := []string{"upgrade gentle-ai"}; !reflect.DeepEqual(*gentleCalls, want) {
		t.Errorf("gentle-ai runs = %v, want %v", *gentleCalls, want)
	}
	hint := "go install github.com/gentleman-programming/gentle-ai/v5/cmd/gentle-ai@latest"
	if got := strings.Count(stdout.String(), hint); got != 1 {
		t.Errorf("hint printed %d times, want 1:\n%s", got, stdout.String())
	}
}

// S5: the install nerv upgrade launches passes --skip-gentle-ai-upgrade,
// since upgradeGentleAI already ran once for that upgrade; this is the
// mechanism that keeps gentle-ai from being upgraded twice.
func TestRunInstall_SkipGentleAIUpgradeFlag_DoesNotUpgrade(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	var stdout, stderr bytes.Buffer
	opts := testOptions(home)
	opts.Runner = baseInstallRunner()
	srv := gentleAIReleaseServer(t, "v5.1.0")
	opts.HTTPClient = srv.Client()
	opts.GentleAIAPIBase = srv.URL
	runBinary, gentleCalls := gentleAIRunBinaryRecorder()
	opts.RunBinary = runBinary

	code := run([]string{"install", "--no-skills", "--no-configure", "--skip-gentle-ai-upgrade"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if len(*gentleCalls) != 0 {
		t.Errorf("gentle-ai runs = %v, want none (--skip-gentle-ai-upgrade)", *gentleCalls)
	}
	if strings.Contains(stdout.String(), "Upgrading gentle-ai") {
		t.Errorf("stdout shows a gentle-ai upgrade despite --skip-gentle-ai-upgrade:\n%s", stdout.String())
	}
}
