package configure

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/war-apps/nerv-kit-by-gentle-ai/layered"
	"github.com/war-apps/nerv-kit-by-gentle-ai/runner"

	"github.com/war-apps/nerv-by-gentle-ai/internal/config"
	"github.com/war-apps/nerv-by-gentle-ai/internal/paths"
	"github.com/war-apps/nerv-by-gentle-ai/internal/workflowconfig"
)

// toolSections are config.yaml's sections that now live in task.yaml and
// release.yaml: a global value of theirs never applies (as before the
// layers), a repository one is still read.
var toolSections = []string{"tasks", "release", "deploy"}

// Rules is config.yaml's layered.Rules: the frozen personal keys are never
// taken from the repository file, and `enabled` and the tool sections are
// read from the repository file only.
func Rules() layered.Rules {
	return layered.Rules{
		Personal: workflowconfig.Personal{}.Has,
		RepoOnly: func(path string) bool {
			if path == "enabled" {
				return true
			}
			for _, s := range toolSections {
				if path == s || strings.HasPrefix(path, s+".") {
					return true
				}
			}
			return false
		},
	}
}

// LayeredPaths finds config.yaml's three files for cwd. Global is
// configOverride or paths.Resolve(home).UserConfig, never the kit's own
// guess: the kit reads %AppData% / $XDG_CONFIG_HOME even for a fake home,
// which would send a test's writes to the real user configuration.
func LayeredPaths(ctx context.Context, r runner.Runner, home, configOverride, cwd string) (layered.Paths, error) {
	p, err := layered.Discover(ctx, r, home, "", "config", cwd)
	if err != nil {
		return layered.Paths{}, err
	}
	p.Global = configOverride
	if p.Global == "" {
		p.Global = paths.Resolve(home).UserConfig
	}
	return p, nil
}

// Initialized reports whether the repository at root opted in to NERV: its
// .ai-workflow/config.yaml has a top-level `enabled: true` (the
// SessionStart hook's rule; a nested one does not count).
func Initialized(root string) (bool, error) {
	data, err := os.ReadFile(paths.ProjectConfig(root))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	value, found := config.Parse(string(data)).Scalar("enabled")
	return found && value == "true", nil
}

// ParseScope maps --scope's value to a layer; "" is global.
func ParseScope(s string) (layered.Layer, error) {
	switch s {
	case "", "global":
		return layered.Global, nil
	case "repo":
		return layered.Repo, nil
	case "local":
		return layered.Local, nil
	}
	return "", fmt.Errorf("invalid scope %q: use global, repo or local", s)
}

// Load resolves config.yaml's layers. Every personal key is a nerv-task
// key under tasks, which config.yaml reads from the repository file only,
// so the kit's advice to move one to the local or global config.yaml
// would still leave it unread: the warning names nerv-task's files.
func Load(p layered.Paths) (layered.Resolved, error) {
	resolved, err := layered.Load(p, Rules())
	for i, w := range resolved.Warnings {
		resolved.Warnings[i] = strings.Replace(w,
			"move it to .ai-workflow/config.local.yaml or your global config.yaml",
			"move it to .ai-workflow/task.local.yaml or your global task.yaml", 1)
	}
	return resolved, err
}
