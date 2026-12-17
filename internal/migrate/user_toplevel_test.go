package migrate_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/war-apps/nerv-by-gentle-ai/internal/migrate"
)

// bothToolsUserOptions migrates the user config only, with nerv-task and
// nerv-release installed (their global files in the world's home).
func (w world) bothToolsUserOptions() migrate.Options {
	return migrate.Options{Home: w.home, User: true, Now: now, TaskYAMLHome: w.taskYAMLHome(), ReleaseYAMLHome: w.releaseYAMLHome()}
}

// nerv migrate --user moves every key of the user config's tasks:,
// release: and deploy: sections, and its defaults.<section> seeds, to the
// top level of the tools' global files (the base layer they read), never
// under a defaults: block; the user config keeps neither. A second run
// changes nothing.
func TestUser_SectionsMoveToToolTopLevel(t *testing.T) {
	w := taskYAMLWorld(t)
	w.write(w.userPaths().UserConfig, "git:\n  worktree: ask\ntasks:\n  provider: teamwork\n  timer_store: ~/t.json\nrelease:\n  build: bash\ndeploy:\n  host: github\n  providers:\n    ssh-compose:\n      ssh_auth: key\ndefaults:\n  tasks:\n    stale_after_hours: 8\n  release:\n    channel: beta\n")
	o := w.bothToolsUserOptions()

	w.migrate(o)

	checks := []struct{ path, want string }{
		{o.TaskYAMLHome, "provider: teamwork\ntimer_store: ~/t.json\nstale_after_hours: 8\n"},
		{o.ReleaseYAMLHome, "release:\n  build: bash\n  channel: beta\ndeploy:\n  host: github\n  providers:\n    ssh-compose:\n      ssh_auth: key\n"},
		{w.userPaths().UserConfig, "git:\n  worktree: ask\n"},
	}
	for _, c := range checks {
		if got, want := yamlMap(t, w.read(c.path)), yamlMap(t, c.want); !reflect.DeepEqual(got, want) {
			t.Errorf("%s =\n%s\nwant the map %v", c.path, w.read(c.path), want)
		}
	}
	for _, path := range []string{o.TaskYAMLHome, o.ReleaseYAMLHome, w.userPaths().UserConfig} {
		if strings.Contains(w.read(path), "defaults:") {
			t.Errorf("%s has a defaults: block:\n%s", path, w.read(path))
		}
	}
	if again := w.plan(o); !again.Empty() {
		t.Errorf("a second run has changes: %s", migrate.Render(again))
	}
}

// Without the tool installed its sections stay in the user config, and
// the run says so.
func TestUser_ToolNotInstalledLeavesSection(t *testing.T) {
	w := taskYAMLWorld(t)
	user := "tasks:\n  timer_store: ~/t.json\nrelease:\n  build: bash\ndeploy:\n  host: github\n"
	w.write(w.userPaths().UserConfig, user)

	p := w.plan(migrate.Options{Home: w.home, User: true, Now: now})
	if !p.Empty() {
		t.Errorf("changes: %s", migrate.Render(p))
	}
	for _, warning := range []string{
		"user config: release:, deploy: kept: nerv-release is not installed",
		"user config: tasks: kept: nerv-task is not installed",
	} {
		if !anyContains(p.Warnings, warning) {
			t.Errorf("no warning %q in %q", warning, p.Warnings)
		}
	}
}

// A defaults.<section> key the top level already sets (in the user
// config's own section, or in the tool's file) is kept in the user config
// and reported; the top-level value wins.
func TestUser_DefaultsConflictKeepsTopLevel(t *testing.T) {
	w := taskYAMLWorld(t)
	w.write(w.userPaths().UserConfig, "tasks:\n  provider: teamwork\ndefaults:\n  tasks:\n    provider: jira-cloud\n")
	o := w.bothToolsUserOptions()

	p, _ := w.migrate(o)

	if got := yamlMap(t, w.read(o.TaskYAMLHome)); !reflect.DeepEqual(got, yamlMap(t, "provider: teamwork\n")) {
		t.Errorf("task.yaml = %v", got)
	}
	if !strings.Contains(w.read(w.userPaths().UserConfig), "jira-cloud") {
		t.Errorf("the conflicting seed left the user config:\n%s", w.read(w.userPaths().UserConfig))
	}
	if !anyContains(p.Warnings, "defaults.tasks.provider: kept") {
		t.Errorf("no conflict warning in %q", p.Warnings)
	}
}
