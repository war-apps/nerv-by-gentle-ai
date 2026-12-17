package migrate

import (
	"slices"
	"strings"

	"github.com/war-apps/nerv-by-gentle-ai/internal/config"
	"github.com/war-apps/nerv-by-gentle-ai/internal/paths"
	"github.com/war-apps/nerv-by-gentle-ai/internal/workflowconfig"
)

// prepareUserSections readies the user configuration's extension sections
// (tasks, release, deploy and their defaults.<section> seeds) for the move
// to the tools' global files (moveUserTaskYAML, moveUserReleaseYAML): it
// converts the task keys, hands the legacy deploy script targets over,
// and reports the sections of a tool that is not installed, which stay
// where they are.
func prepareUserSections(p *Plan, o Options, u *userState) error {
	// The task conversions first, so a removed provider is dropped rather
	// than moved into a seed; on a converted file they change nothing.
	if err := migrateTasks(p, u.doc, "user config"); err != nil {
		return err
	}
	// Both the seeds and a deploy: block that is about to move under them:
	// with nerv-release they reach the global release.yaml as they are
	// (moveUserReleaseYAML), for nerv-release migrate --user to convert.
	legacy := &legacyHandOff{target: o.ReleaseYAMLHome}
	if err := legacy.takeReleaseYAML(); err != nil {
		return err
	}
	for _, key := range []string{"deploy", workflowconfig.DefaultsKey} {
		if err := takeScriptTargets(legacy, u.doc, key, "user config"); err != nil {
			return err
		}
	}
	legacy.finish(p, &p.LegacyReleaseUser)
	root, err := parseYAML(u.doc.String())
	if err != nil {
		return refuse("the user config %s is not valid YAML: %v", u.path, err)
	}
	for _, tool := range []struct {
		home, name string
		sections   []string
	}{
		{o.TaskYAMLHome, "nerv-task", []string{"tasks"}},
		{o.ReleaseYAMLHome, "nerv-release", releaseSections},
	} {
		if tool.home != "" {
			continue
		}
		var present []string
		for _, section := range tool.sections {
			for _, path := range []string{section, workflowconfig.DefaultsKey + "." + section} {
				if nodeAt(root, path) != nil {
					present = append(present, path+":")
				}
			}
		}
		if len(present) > 0 {
			p.warn("user config: %s kept: %s is not installed", strings.Join(present, ", "), tool.name)
		}
	}
	return nil
}

// seedTaskProvider copies the user's tasks.provider (userProvider) into a
// project file that has none: the user's no longer applies at run time,
// so a repository that relied on it keeps its provider.
func seedTaskProvider(p *Plan, o Options, doc *config.Document) {
	if _, set := doc.Scalar("tasks.provider"); set {
		return
	}
	v := userProvider(o)
	if v == "" || slices.Contains(RemovedProviders, v) {
		return
	}
	doc.SetScalar("tasks.provider", v)
	p.note("tasks.provider: %s copied from the user config into %s: the user's no longer applies at run time", v, paths.ProjectConfigFile)
}
