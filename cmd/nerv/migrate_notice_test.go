package main

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"
)

func migrateNotice(t *testing.T, opts options) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run([]string{"migrate-notice"}, &out, &errOut, opts)
	return code, out.String(), errOut.String()
}

func TestMigrateNotice_PrintsWhenPending(t *testing.T) {
	opts, _, _ := toolMigrateWorld(t, true, true, "nerv-task", "nerv-release")

	code, out, errOut := migrateNotice(t, opts)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	want := "This repository's configuration needs a clean-up (.ai-workflow/task.yaml, .ai-workflow/release.yaml): offer the user nerv migrate (nerv migrate --dry-run shows its steps; the user runs nerv migrate in a terminal, where each tool asks before moving a personal key).\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

func TestMigrateNotice_NamesNervsOwnFile(t *testing.T) {
	opts, top, _ := toolMigrateWorld(t, false, false)
	writeFile(t, filepath.Join(top, ".ai-workflow", "config.yaml"), "enabled: true\ntasks:\n  provider: teamwork\n")
	opts = toolsInstalledOpts(opts.Home, top, "nerv-task")
	opts.Runner.(*runnertest.FakeRunner).Responses["/usr/bin/nerv-task migrate --dry-run --json --cwd "+top] = runnertest.Response{Stdout: `{"changes": []}`}

	_, out, _ := migrateNotice(t, opts)
	contains(t, "the notice", out, "needs a clean-up (.ai-workflow/config.yaml)")
}

func TestMigrateNotice_SilentWhenClean(t *testing.T) {
	opts, _, _ := toolMigrateWorld(t, false, false, "nerv-task", "nerv-release")

	if code, out, errOut := migrateNotice(t, opts); code != 0 || out != "" || errOut != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want silence", code, out, errOut)
	}
}

func TestMigrateNotice_SilentOutsideARepository(t *testing.T) {
	opts, _, _ := toolMigrateWorld(t, true, true, "nerv-task")
	opts.Runner.(*runnertest.FakeRunner).Responses["git -C . rev-parse --show-toplevel"] = runnertest.Response{ExitCode: 128, Stderr: "fatal: not a git repository"}

	if code, out, errOut := migrateNotice(t, opts); code != 0 || out != "" || errOut != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want silence", code, out, errOut)
	}
}

// blockingRunner answers like its FakeRunner, except that a tool's
// migrate check hangs until the context ends.
type blockingRunner struct{ *runnertest.FakeRunner }

func (b blockingRunner) Run(ctx context.Context, name string, args ...string) (string, string, int, error) {
	if slices.Contains(args, "migrate") {
		<-ctx.Done()
		return "", "", -1, ctx.Err()
	}
	return b.FakeRunner.Run(ctx, name, args...)
}

func TestMigrateNotice_SilentOnToolTimeout(t *testing.T) {
	opts, _, _ := toolMigrateWorld(t, true, true, "nerv-task", "nerv-release")
	opts.Runner = blockingRunner{opts.Runner.(*runnertest.FakeRunner)}
	defer func(d time.Duration) { migrateNoticeTimeout = d }(migrateNoticeTimeout)
	migrateNoticeTimeout = 50 * time.Millisecond

	start := time.Now()
	code, out, errOut := migrateNotice(t, opts)
	if code != 0 || out != "" || errOut != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want silence", code, out, errOut)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("the notice took %v, want it bounded by its timeout", d)
	}
}

// A tool's repository file with keys to clean up is named in doctor's
// migration row, with nerv migrate as the step.
func TestDoctor_MigrationNamesToolFiles(t *testing.T) {
	w := newDoctorWorld(t)
	w.opts.GOOS = "linux"
	w.opts.LookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	w.runner.Responses["/usr/bin/nerv-task migrate --dry-run --json --cwd "+w.top] = runnertest.Response{Stdout: `{"changes": [{"action": "drop", "key": "timer_store"}]}`}
	w.runner.Responses["/usr/bin/nerv-release migrate --json --cwd "+w.top] = runnertest.Response{Stdout: `{"pending": false}`}

	_, out, _ := w.doctor()
	contains(t, "the report", out,
		"  [!!]  migration    .ai-workflow/task.yaml has keys to clean up (nerv-task migrate)",
		stepMigrate)
	lacks(t, "the report", out, "release.yaml has keys")
}

// The notice runs inside the hook's short budget: each installed tool is
// looked up (its version asked) once, not once per step.
func TestMigrateNotice_LooksEachToolUpOnce(t *testing.T) {
	opts, _, _ := toolMigrateWorld(t, true, true, "nerv-task", "nerv-release")

	if code, _, errOut := migrateNotice(t, opts); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	lookups := map[string]int{}
	for _, c := range opts.Runner.(*runnertest.FakeRunner).Calls {
		if len(c.Args) > 0 && c.Args[0] == "version" {
			lookups[c.Name]++
		}
	}
	for _, bin := range []string{"/usr/bin/nerv-task", "/usr/bin/nerv-release"} {
		if lookups[bin] != 1 {
			t.Errorf("%s version runs = %d, want 1 (all: %v)", bin, lookups[bin], lookups)
		}
	}
}
