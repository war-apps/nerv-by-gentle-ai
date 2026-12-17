package wizard_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"

	nerv "github.com/war-apps/nerv-by-gentle-ai"
	"github.com/war-apps/nerv-by-gentle-ai/internal/configure"
	"github.com/war-apps/nerv-by-gentle-ai/internal/wizard"
)

const scopePrompt = "Save to: [g]lobal, [r]epository (shared), [l]ocal (only me) [g]: "

// userConfigAnswers changes git.base_branch to develop2, keeps every other
// user-config field and confirms the write.
func userConfigAnswers(first ...string) string {
	lines := append(first, "develop2")
	for i := 0; i < 11; i++ {
		lines = append(lines, "")
	}
	return strings.Join(append(lines, "y"), "\n") + "\n"
}

func TestWizard_AsksScopeInInitializedRepo(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".ai-workflow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".ai-workflow", "config.yaml"), []byte("enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &runnertest.FakeRunner{
		Responses: map[string]runnertest.Response{
			"git -C " + repo + " rev-parse --show-toplevel":                                             {Stdout: repo + "\n"},
			"git -C " + repo + " check-ignore -q .ai-workflow/x.local.yaml":                             {ExitCode: 1},
			"git -C " + repo + " check-ignore -q .ai-workflow/x.local.yaml.bak-configure-20261215-1000": {ExitCode: 1},
		},
		Default: runnertest.Response{ExitCode: 128},
	}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: runner, Now: fixedNow, LookPath: lookPathNone}
	opts := skipAll()
	opts.Paths = configure.ResolvePaths(home, "")
	opts.Cwd = repo

	var out bytes.Buffer
	if _, err := wizard.Run(deps, strings.NewReader(userConfigAnswers("l")), &out, opts); err != nil {
		t.Fatalf("Run() error = %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), scopePrompt) {
		t.Errorf("no scope prompt:\n%s", out.String())
	}
	local, err := os.ReadFile(filepath.Join(repo, ".ai-workflow", "config.local.yaml"))
	if err != nil || !strings.Contains(string(local), "base_branch: develop2") {
		t.Errorf("local file = %q, %v", local, err)
	}
	if _, err := os.Stat(opts.Paths.Config); !os.IsNotExist(err) {
		t.Error("the global file was written")
	}
	if ignore, _ := os.ReadFile(filepath.Join(repo, ".gitignore")); string(ignore) != ".ai-workflow/*.local.yaml*\n" {
		t.Errorf(".gitignore = %q", ignore)
	}
}

func TestWizard_NoScopeQuestionOutsideRepo(t *testing.T) {
	home := t.TempDir()
	runner := &runnertest.FakeRunner{Default: runnertest.Response{ExitCode: 128}}
	deps := configure.Deps{Home: home, FS: nerv.PluginFS(), Runner: runner, Now: fixedNow, LookPath: lookPathNone}
	opts := skipAll()
	opts.Paths = configure.ResolvePaths(home, "")
	opts.Cwd = t.TempDir()

	var out bytes.Buffer
	if _, err := wizard.Run(deps, strings.NewReader(userConfigAnswers()), &out, opts); err != nil {
		t.Fatalf("Run() error = %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "Save to:") {
		t.Errorf("scope prompt outside a repository:\n%s", out.String())
	}
	if global, err := os.ReadFile(opts.Paths.Config); err != nil || !strings.Contains(string(global), "base_branch: develop2") {
		t.Errorf("global file = %q, %v", global, err)
	}
}
