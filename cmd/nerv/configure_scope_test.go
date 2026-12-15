package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"
)

// configure runs `nerv configure` with args in w and returns its exit code
// and output.
func (w *showWorld) configure(args ...string) (int, string, string) {
	w.t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(append([]string{"configure"}, args...), &stdout, &stderr, w.opts)
	return code, stdout.String(), stderr.String()
}

func (w *showWorld) read(path string) string {
	w.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

// initialized gives w's repository `enabled: true` and lets git answer
// check-ignore (exit 1: not ignored yet).
func (w *showWorld) initialized() {
	w.write(w.repo(), "# team settings\nenabled: true\n")
	responses := w.opts.Runner.(*runnertest.FakeRunner).Responses
	responses["git -C "+w.root+" check-ignore -q .ai-workflow/x.local.yaml"] = runnertest.Response{ExitCode: 1}
	responses["git -C "+w.root+" check-ignore -q .ai-workflow/x.local.yaml.bak-configure-20261215-1000"] = runnertest.Response{ExitCode: 1}
}

func TestConfigureSet_ScopeRepoWritesTheRepositoryFile(t *testing.T) {
	w := newShowWorld(t)
	w.initialized()
	if code, out, errOut := w.configure("--set", "git.base_branch=develop", "--scope", "repo", "--cwd", w.root); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if got := w.read(w.repo()); !strings.HasPrefix(got, "# team settings\nenabled: true\n") || !strings.Contains(got, "base_branch: develop") {
		t.Errorf("repository file =\n%s", got)
	}
	if _, err := os.Stat(w.global()); !os.IsNotExist(err) {
		t.Error("the global file was written")
	}
}

func TestConfigureSet_ScopeLocalWritesAndIgnores(t *testing.T) {
	w := newShowWorld(t)
	w.initialized()
	if code, out, errOut := w.configure("--set", "git.worktree=never", "--scope", "local", "--cwd", w.root); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if got := w.read(filepath.Join(w.root, ".gitignore")); got != ".ai-workflow/*.local.yaml*\n" {
		t.Errorf(".gitignore = %q", got)
	}
	if got := w.read(w.local()); got != "git:\n  worktree: never\n" {
		t.Errorf("local file = %q", got)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(w.local()); info.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v", info.Mode().Perm())
		}
	}
}

// A list key is written the way the global write writes it.
func TestConfigureSet_ScopeLocalListKeyFormatting(t *testing.T) {
	w := newShowWorld(t)
	w.initialized()
	w.configure("--set", "critical_paths=src/a,src/b", "--scope", "local", "--cwd", w.root)
	w.configure("--set", "critical_paths=src/a,src/b")
	local, global := w.read(w.local()), w.read(w.global())
	if !strings.HasSuffix(global, local) {
		t.Errorf("local file\n%s\nis not formatted like the global one\n%s", local, global)
	}
}

func TestConfigureSet_ScopeRepoNeedsInitialized(t *testing.T) {
	w := newShowWorld(t)
	w.write(w.repo(), "enabled: false\n")
	code, out, _ := w.configure("--set", "git.base_branch=develop", "--scope", "repo", "--cwd", w.root)
	want := w.root + " is not initialized for NERV: run nerv configure --init-repo " + w.root
	if code != 1 || !strings.Contains(out, want) {
		t.Errorf("exit %d, out %q; want %q", code, out, want)
	}
}

func TestConfigureSet_DefaultScopeIsGlobal(t *testing.T) {
	w := newShowWorld(t)
	code, out, _ := w.configure("--set", "git.base_branch=main", "--json")
	var res struct {
		Scope      string `json:"scope"`
		ConfigPath string `json:"config_path"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != 0 {
		t.Fatalf("exit %d, %v\n%s", code, err, out)
	}
	if res.Scope != "global" || res.ConfigPath != w.global() {
		t.Errorf("result = %+v", res)
	}
}

func TestConfigureSetModel_RefusesScope(t *testing.T) {
	w := newShowWorld(t)
	code, _, errOut := w.configure("--set-model", "coder=sonnet", "--scope", "local")
	if code != 2 || !strings.Contains(errOut, "--scope applies to --set only: models are saved globally") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestConfigureSet_BadScope(t *testing.T) {
	w := newShowWorld(t)
	code, _, errOut := w.configure("--set", "git.base_branch=main", "--scope", "team")
	if code != 2 || !strings.Contains(errOut, "use global, repo or local") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}
