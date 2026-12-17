package configure_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/war-apps/nerv-kit-by-gentle-ai/layered"
	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"

	"github.com/war-apps/nerv-by-gentle-ai/internal/configure"
	"github.com/war-apps/nerv-by-gentle-ai/internal/paths"
)

func TestRules_RepoOnly(t *testing.T) {
	r := configure.Rules()
	for path, want := range map[string]bool{
		"enabled": true, "tasks.provider": true, "release.projects": true, "deploy.targets": true,
		"git.base_branch": false, "models.coder": false, "tasksx": false,
	} {
		if got := r.RepoOnly(path); got != want {
			t.Errorf("RepoOnly(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestRules_Personal(t *testing.T) {
	r := configure.Rules()
	if !r.Personal("tasks.providers.teamwork.assignee_id") || r.Personal("git.base_branch") {
		t.Error("Personal must match the frozen personal keys only")
	}
}

func toplevelRunner(cwd, root string) *runnertest.FakeRunner {
	return &runnertest.FakeRunner{
		Responses: map[string]runnertest.Response{"git -C " + cwd + " rev-parse --show-toplevel": {Stdout: root + "\n"}},
		Default:   runnertest.Response{ExitCode: 128},
	}
}

func TestLayeredPaths_GlobalIsNervsResolver(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AppData", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, err := configure.LayeredPaths(context.Background(), &runnertest.FakeRunner{Default: runnertest.Response{ExitCode: 128}}, home, "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if p.Global != paths.Resolve(home).UserConfig || p.Repo != "" || p.Tool != "config" {
		t.Errorf("paths = %+v, want Global %s", p, paths.Resolve(home).UserConfig)
	}
}

func TestLayeredPaths_ConfigOverride(t *testing.T) {
	override := filepath.Join(t.TempDir(), "c.yaml")
	p, _ := configure.LayeredPaths(context.Background(), &runnertest.FakeRunner{Default: runnertest.Response{ExitCode: 128}}, t.TempDir(), override, t.TempDir())
	if p.Global != override {
		t.Errorf("Global = %s", p.Global)
	}
}

func TestLayeredPaths_RepoAndLocal(t *testing.T) {
	root := t.TempDir()
	p, err := configure.LayeredPaths(context.Background(), toplevelRunner(root, root), t.TempDir(), "", root)
	if err != nil {
		t.Fatal(err)
	}
	if p.Repo != paths.ProjectConfig(root) || p.Local != layered.LocalPath(root, "config") {
		t.Errorf("paths = %+v", p)
	}
}

func TestInitialized(t *testing.T) {
	for content, want := range map[string]bool{
		"enabled: true\n":       true,
		"enabled: true # on\n":  true,
		"enabled: false\n":      false,
		"x:\n  enabled: true\n": false,
		"":                      false,
	} {
		root := t.TempDir()
		if content != "" {
			if err := os.MkdirAll(filepath.Dir(paths.ProjectConfig(root)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(paths.ProjectConfig(root), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := configure.Initialized(root)
		if err != nil || got != want {
			t.Errorf("%q: %v, %v; want %v", content, got, err, want)
		}
	}
}

func TestParseScope(t *testing.T) {
	for in, want := range map[string]layered.Layer{"": layered.Global, "global": layered.Global, "repo": layered.Repo, "local": layered.Local} {
		if got, err := configure.ParseScope(in); err != nil || got != want {
			t.Errorf("%q: %s, %v", in, got, err)
		}
	}
	if _, err := configure.ParseScope("bogus"); err == nil || !strings.Contains(err.Error(), "global, repo or local") {
		t.Errorf("err = %v", err)
	}
}
