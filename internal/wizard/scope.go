package wizard

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/war-apps/nerv-kit-by-gentle-ai/layered"

	"github.com/war-apps/nerv-by-gentle-ai/internal/configure"
)

// scopeChoices are the save scopes in prompt order, worded as the kit's
// layered.AskScope words them (the session reads its own scanner, so the
// kit's *bufio.Reader prompt cannot share the input).
var scopeChoices = []struct {
	layer        layered.Layer
	letter, word string
	label        string
}{
	{layered.Global, "g", "global", "[g]lobal"},
	{layered.Repo, "r", "repository", "[r]epository (shared)"},
	{layered.Local, "l", "local", "[l]ocal (only me)"},
}

// chooseScope returns paths pointed at the file the user-config section
// writes. Inside a repository initialized for NERV it asks where to save;
// anywhere else (no cwd, no repository, git unavailable) it keeps the
// global file without asking.
func chooseScope(deps Deps, paths configure.Paths, cwd string, s *session) (configure.Paths, error) {
	if cwd == "" {
		return paths, nil
	}
	lp, err := configure.LayeredPaths(context.Background(), deps.Runner, deps.Home, paths.Config, cwd)
	if err != nil || lp.Root == "" {
		return paths, nil
	}
	initialized, err := configure.Initialized(lp.Root)
	if err != nil || !initialized {
		return paths, nil
	}
	scope, err := s.scope(layered.Allowed(true, false))
	if err != nil {
		return paths, err
	}
	switch scope {
	case layered.Repo:
		paths.Config, paths.Scope = lp.Repo, layered.Repo
	case layered.Local:
		paths.Config, paths.Scope = lp.Local, layered.Local
	}
	return paths, nil
}

// ensureIgnored keeps a local file out of git before the section writes it.
func ensureIgnored(deps Deps, paths configure.Paths) error {
	if paths.Scope != layered.Local {
		return nil
	}
	// The local file is <root>/.ai-workflow/config.local.yaml.
	root := filepath.Dir(filepath.Dir(paths.Config))
	_, err := layered.EnsureIgnored(context.Background(), deps.Runner, root)
	return err
}

// scope asks where to save, listing only allowed; a blank answer is the
// global file. An answer outside allowed asks again; the third gives up.
func (s *session) scope(allowed []layered.Layer) (layered.Layer, error) {
	var labels []string
	for _, c := range scopeChoices {
		for _, a := range allowed {
			if a == c.layer {
				labels = append(labels, c.label)
			}
		}
	}
	prompt := "Save to: " + strings.Join(labels, ", ") + " [g]: "
	for attempt := 0; attempt < 3; attempt++ {
		fmt.Fprint(s.out, s.st.label(prompt))
		line, eof := s.readLine()
		if eof {
			return "", ErrInputClosed
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		if answer == "" {
			return layered.Global, nil
		}
		for _, c := range scopeChoices {
			if answer == c.letter || answer == c.word {
				for _, a := range allowed {
					if a == c.layer {
						return c.layer, nil
					}
				}
			}
		}
	}
	return "", errors.New("no valid scope chosen")
}
