package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/war-apps/nerv-by-gentle-ai/internal/version"
)

// seedMaterializedPlugin writes the plugin.json an earlier nerv install left
// under <home>/.nerv/marketplace/plugin, at the given version.
func seedMaterializedPlugin(t *testing.T, home, pluginVersion string) {
	t.Helper()
	dir := filepath.Join(home, ".nerv", "marketplace", "plugin", ".claude-plugin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"nerv","version":"` + pluginVersion + `"}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

const sameVersionPrompt = "is already installed. Change the configuration? [y/N]: "

func sameVersionInstall(t *testing.T, stdin string) (int, string) {
	t.Helper()
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	opts := testOptions(home)
	current, err := version.PluginVersion(opts.PluginFS)
	if err != nil {
		t.Fatal(err)
	}
	seedMaterializedPlugin(t, home, current)
	opts.IsTerminal = func() bool { return true }
	opts.Runner = baseInstallRunner()
	opts.Stdin = strings.NewReader(stdin)

	var stdout, stderr bytes.Buffer
	code := run([]string{"install", "--no-skills", "--no-tools"}, &stdout, &stderr, opts)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	return code, stdout.String()
}

func TestRunInstall_SameVersion_DefaultAnswer_KeepsConfiguration(t *testing.T) {
	_, out := sameVersionInstall(t, "\n")

	if !strings.Contains(out, sameVersionPrompt) {
		t.Errorf("expected the same-version prompt, got:\n%s", out)
	}
	if strings.Contains(out, "NERV Setup Wizard") {
		t.Errorf("wizard ran although the answer was the default No:\n%s", out)
	}
	if !strings.Contains(out, "Configuration unchanged. Run `nerv configure` to change it later.") {
		t.Errorf("expected the unchanged-configuration hint, got:\n%s", out)
	}
}

func TestRunInstall_SameVersion_Yes_RunsWizard(t *testing.T) {
	_, out := sameVersionInstall(t, "y\n"+strings.Repeat("\n", 60))

	if !strings.Contains(out, sameVersionPrompt) {
		t.Errorf("expected the same-version prompt, got:\n%s", out)
	}
	if !strings.Contains(out, "NERV Setup Wizard") {
		t.Errorf("expected the wizard to run after y, got:\n%s", out)
	}
}

func TestRunInstall_OlderVersionInstalled_RunsWizardWithoutPrompt(t *testing.T) {
	home := t.TempDir()
	seedInstalledPluginsForCLI(t, home)
	seedMaterializedPlugin(t, home, "0.0.1")
	opts := testOptions(home)
	opts.IsTerminal = func() bool { return true }
	opts.Runner = baseInstallRunner()
	opts.Stdin = strings.NewReader(strings.Repeat("\n", 60))

	var stdout, stderr bytes.Buffer
	code := run([]string{"install", "--no-skills", "--no-tools"}, &stdout, &stderr, opts)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), sameVersionPrompt) {
		t.Errorf("same-version prompt shown for an older installed version:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "NERV Setup Wizard") {
		t.Errorf("expected the wizard to run, got:\n%s", stdout.String())
	}
}
