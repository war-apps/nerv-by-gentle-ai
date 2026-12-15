package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"

	"github.com/war-apps/nerv-by-gentle-ai/internal/paths"
)

// showWorld is a fake home with a repository at root.
type showWorld struct {
	t          *testing.T
	opts       options
	home, root string
}

func newShowWorld(t *testing.T) *showWorld {
	t.Helper()
	w := &showWorld{t: t, home: t.TempDir(), root: t.TempDir()}
	w.opts = testOptions(w.home)
	w.opts.Runner = &runnertest.FakeRunner{
		Responses: map[string]runnertest.Response{"git -C " + w.root + " rev-parse --show-toplevel": {Stdout: w.root + "\n"}},
		Default:   runnertest.Response{ExitCode: 128},
	}
	return w
}

func (w *showWorld) write(path, content string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *showWorld) global() string { return paths.Resolve(w.home).UserConfig }
func (w *showWorld) repo() string   { return paths.ProjectConfig(w.root) }
func (w *showWorld) local() string {
	return filepath.Join(w.root, ".ai-workflow", "config.local.yaml")
}

type shown struct {
	Values   map[string]any    `json:"values"`
	Sources  map[string]string `json:"sources"`
	Warnings []string          `json:"warnings"`
}

func (w *showWorld) show(args ...string) (int, shown, string) {
	w.t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(append([]string{"config", "show", "--json"}, args...), &stdout, &stderr, w.opts)
	var out shown
	if code == 0 {
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			w.t.Fatalf("%v\n%s", err, stdout.String())
		}
	}
	return code, out, stderr.String()
}

func TestConfigShow_MergesLayers(t *testing.T) {
	w := newShowWorld(t)
	w.write(w.global(), "git:\n  base_branch: main\n  worktree: ask\n")
	w.write(w.repo(), "enabled: true\ngit:\n  base_branch: develop\n")
	w.write(w.local(), "git:\n  worktree: never\n")
	code, out, errOut := w.show("--cwd", w.root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	git := out.Values["git"].(map[string]any)
	if git["base_branch"] != "develop" || git["worktree"] != "never" || out.Values["enabled"] != true {
		t.Errorf("values = %v", out.Values)
	}
	if out.Sources["git.base_branch"] != "repo" || out.Sources["git.worktree"] != "local" {
		t.Errorf("sources = %v", out.Sources)
	}
}

func TestConfigShow_ToolSectionsFromGlobalIgnored(t *testing.T) {
	w := newShowWorld(t)
	w.write(w.global(), "tasks:\n  provider: teamwork\n")
	if _, out, _ := w.show("--cwd", w.root); out.Values["tasks"] != nil {
		t.Errorf("global tasks applied: %v", out.Values)
	}
	w.write(w.repo(), "tasks:\n  provider: teamwork\n")
	if _, out, _ := w.show("--cwd", w.root); out.Values["tasks"] == nil {
		t.Errorf("repository tasks missing: %v", out.Values)
	}
}

func TestConfigShow_PersonalInRepoWarns(t *testing.T) {
	w := newShowWorld(t)
	w.write(w.repo(), "tasks:\n  providers:\n    teamwork:\n      assignee_id: 7\n")
	_, out, _ := w.show("--cwd", w.root)
	if len(out.Warnings) != 1 || !strings.HasPrefix(out.Warnings[0], "tasks.providers.teamwork.assignee_id is personal and is ignored in ") {
		t.Errorf("warnings = %q", out.Warnings)
	}
	if out.Sources["tasks.providers.teamwork.assignee_id"] != "" {
		t.Error("the personal value applied")
	}
}

func TestConfigShow_OutsideRepo(t *testing.T) {
	w := newShowWorld(t)
	w.write(w.global(), "git:\n  base_branch: main\n")
	code, out, _ := w.show("--cwd", t.TempDir())
	if code != 0 || out.Sources["git.base_branch"] != "global" {
		t.Errorf("exit %d, %v", code, out)
	}
}

func TestConfigShow_RefusesPreviousUserFile(t *testing.T) {
	w := newShowWorld(t)
	w.write(paths.Resolve(w.home).PreviousUserConfig, "a: 1\n")
	code, _, errOut := w.show("--cwd", w.root)
	if code != 1 || !strings.Contains(errOut, "nerv migrate") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestConfigShow_UsageError(t *testing.T) {
	w := newShowWorld(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"config", "bogus"}, &stdout, &stderr, w.opts); code != 2 || !strings.Contains(stderr.String(), "usage: nerv config show") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

// Review I4: personal task keys belong to nerv-task's files; the warning
// must not send the user to config.yaml files that ignore tasks.* too.
func TestConfigShow_PersonalWarningNamesTaskFiles(t *testing.T) {
	w := newShowWorld(t)
	w.write(w.repo(), "tasks:\n  timer_store: x\n")
	_, out, _ := w.show("--cwd", w.root)
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "move it to .ai-workflow/task.local.yaml or your global task.yaml") {
		t.Errorf("warnings = %q", out.Warnings)
	}
}
