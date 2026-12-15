package nerv_test

import (
	"os"
	"strings"
	"testing"
)

// The plugin's prose reads one resolved configuration (nerv config show
// --json) instead of merging the YAML files itself, and the commands that
// save configuration offer the save scope.
func TestConfigScopesProse(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, path := range []string{
		"plugin/skills/nerv-orchestrator/SKILL.md",
		"plugin/commands/status.md",
		"plugin/commands/init.md",
	} {
		if !strings.Contains(read(path), "nerv config show --json") {
			t.Errorf("%s does not read nerv config show --json", path)
		}
	}
	for _, path := range []string{"plugin/commands/configure.md", "plugin/commands/init.md"} {
		text := read(path)
		for _, want := range []string{"--scope", "config.local.yaml"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not mention %s", path, want)
			}
		}
	}
	if strings.Contains(read("plugin/skills/nerv-orchestrator/SKILL.md"), "Resolve NERV configuration from exactly two files") {
		t.Error("SKILL.md still resolves configuration from two files")
	}
}
