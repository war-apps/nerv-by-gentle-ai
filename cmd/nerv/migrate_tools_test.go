package main

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"
)

// toolMigrateWorld is a repository whose config.yaml has nothing for nerv
// to migrate, with tools installed, nerv-task's and nerv-release's pending
// checks answering pendingTask and pendingRelease, and a RunBinary that
// records every run.
func toolMigrateWorld(t *testing.T, pendingTask, pendingRelease bool, tools ...string) (options, string, *[]string) {
	t.Helper()
	home, top := t.TempDir(), filepath.Join(t.TempDir(), "repo")
	writeFile(t, filepath.Join(top, ".ai-workflow", "config.yaml"), "enabled: true\n")
	opts := toolsInstalledOpts(home, top, tools...)
	fake := opts.Runner.(*runnertest.FakeRunner)
	taskJSON := `{"changes": []}`
	if pendingTask {
		taskJSON = `{"changes": [{"action": "drop", "key": "timer_store", "from": "x"}]}`
	}
	fake.Responses["/usr/bin/nerv-task migrate --dry-run --json --cwd "+top] = runnertest.Response{Stdout: taskJSON}
	fake.Responses["/usr/bin/nerv-release migrate --json --cwd "+top] = runnertest.Response{Stdout: `{"pending": ` + map[bool]string{true: "true", false: "false"}[pendingRelease] + `, "changes": 1, "notes": [], "warnings": []}`}
	var runs []string
	opts.RunBinary = func(_ context.Context, bin string, args []string, _, _ io.Writer) (int, error) {
		runs = append(runs, bin+" "+strings.Join(args, " "))
		return 0, nil
	}
	return opts, top, &runs
}

func TestMigrateRepo_RunsToolMigrations(t *testing.T) {
	opts, top, runs := toolMigrateWorld(t, true, true, "nerv-task", "nerv-release")

	code, out, errOut := runMigrateCLI(t, opts)
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	want := []string{"/usr/bin/nerv-task migrate --cwd " + top, "/usr/bin/nerv-release migrate --cwd " + top}
	if !slices.Equal(*runs, want) {
		t.Errorf("runs = %q, want %q", *runs, want)
	}
	contains(t, "the output", out, "nerv migrate: running nerv-task migrate --cwd "+top)
}

func TestMigrateRepo_ToolWithNothingPendingIsNotRun(t *testing.T) {
	opts, top, runs := toolMigrateWorld(t, false, true, "nerv-task", "nerv-release")

	if code, out, errOut := runMigrateCLI(t, opts); code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if want := []string{"/usr/bin/nerv-release migrate --cwd " + top}; !slices.Equal(*runs, want) {
		t.Errorf("runs = %q, want %q", *runs, want)
	}
}

func TestMigrateRepo_ToolNotInstalledIsSkipped(t *testing.T) {
	opts, _, runs := toolMigrateWorld(t, true, true)

	if code, out, errOut := runMigrateCLI(t, opts); code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if len(*runs) != 0 {
		t.Errorf("runs = %q, want none", *runs)
	}
	for _, c := range opts.Runner.(*runnertest.FakeRunner).Calls {
		if slices.Contains(c.Args, "migrate") {
			t.Errorf("a pending check ran for a tool that is not installed: %q", c)
		}
	}
}

func TestMigrateRepo_DryRunNamesToolMigrations(t *testing.T) {
	opts, top, runs := toolMigrateWorld(t, true, false, "nerv-task", "nerv-release")

	code, out, errOut := runMigrateCLI(t, opts, "--dry-run")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if len(*runs) != 0 {
		t.Errorf("a dry run ran %q", *runs)
	}
	contains(t, "the output", out, "nerv migrate would then run nerv-task migrate --cwd "+top)
}
