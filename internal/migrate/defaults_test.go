package migrate_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/war-apps/nerv-by-gentle-ai/internal/migrate"
	"gopkg.in/yaml.v3"
)

// userWorld is a home with a today's user config.yaml and, at root, a
// repository with today's project file.
func userWorld(t *testing.T, user, project string) world {
	t.Helper()
	w := world{t: t, root: filepath.Join(t.TempDir(), "repo"), home: t.TempDir()}
	if user != "" {
		w.write(w.userPaths().UserConfig, user)
	}
	if project != "" {
		w.write(".ai-workflow/config.yaml", project)
	}
	return w
}

func yamlMap(t *testing.T, text string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal([]byte(text), &m); err != nil {
		t.Fatalf("not valid YAML: %v\n%s", err, text)
	}
	return m
}

func userOnly(w world) migrate.Options {
	return migrate.Options{Home: w.home, User: true, Now: now}
}

// nerv migrate --user, with both tools installed, moves the user file's
// task, release and deploy keys (run-time and personal alike) to the top
// level of the tools' global files, keeps the rest and its comments, backs
// the user file up, and a second run changes nothing.
func TestUserDefaults_RunTimeKeysMoveToTheToolFiles(t *testing.T) {
	w := userWorld(t, "# my config\ngit:\n  worktree: ask\ntasks:\n  provider: teamwork\n  timer_store: ~/t.json\n  events:\n    run.closed: off\n  providers:\n    teamwork:\n      assignee_id: 7\n      project_id: 1\nrelease:\n  build: bash\ndeploy:\n  host: github\n  providers:\n    ssh-compose:\n      ssh_auth: key\n", "")
	userPath := w.userPaths().UserConfig
	o := w.bothToolsUserOptions()

	p, backups := w.migrate(o)
	if got, want := yamlMap(t, w.read(userPath)), yamlMap(t, "git: {worktree: ask}\n"); !reflect.DeepEqual(got, want) {
		t.Errorf("user config =\n%s\nwant the map %v", w.read(userPath), want)
	}
	contains(t, "the user config", w.read(userPath), "# my config\n")
	checks := []struct{ path, want string }{
		{o.TaskYAMLHome, "provider: teamwork\ntimer_store: ~/t.json\nevents: {run.closed: \"off\"}\nproviders: {teamwork: {assignee_id: 7, project_id: 1}}\n"},
		{o.ReleaseYAMLHome, "release: {build: bash}\ndeploy: {host: github, providers: {ssh-compose: {ssh_auth: key}}}\n"},
	}
	for _, c := range checks {
		if got, want := yamlMap(t, w.read(c.path)), yamlMap(t, c.want); !reflect.DeepEqual(got, want) {
			t.Errorf("%s =\n%s\nwant the map %v", c.path, w.read(c.path), want)
		}
	}
	var userBackups []string
	for _, b := range backups {
		if filepath.Dir(b) == filepath.Dir(userPath) && strings.HasPrefix(filepath.Base(b), filepath.Base(userPath)) {
			userBackups = append(userBackups, b)
		}
	}
	if len(userBackups) != 1 {
		t.Errorf("backups = %v, want one of %s", backups, userPath)
	} else if data, err := os.ReadFile(userBackups[0]); err != nil || !anyContains([]string{string(data)}, "  provider: teamwork\n") {
		t.Errorf("the backup does not hold the old file: %v", err)
	}
	if !anyContains(p.Notes, "tasks.provider") || !anyContains(p.Notes, o.TaskYAMLHome) {
		t.Errorf("no note about the moved task keys in %q", p.Notes)
	}
	if again := w.plan(o); !again.Empty() {
		t.Errorf("a second run has changes: %s", migrate.Render(again))
	}
}

// A removed provider is dropped, not moved under defaults:, so a setup
// never copies it into a new project; the legacy rounding_minutes still
// moves to the teamwork provider and stays personal.
func TestUserDefaults_RemovedProviderIsDroppedNotMoved(t *testing.T) {
	w := userWorld(t, "tasks:\n  rounding_minutes: 15\n  provider: jira\n", "")
	userPath := w.userPaths().UserConfig

	p, _ := w.migrate(userOnly(w))
	got := yamlMap(t, w.read(userPath))
	want := yamlMap(t, "tasks:\n  providers: {teamwork: {rounding_minutes: 15}}\n")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("user config =\n%s\nwant the map %v", w.read(userPath), want)
	}
	if !anyContains(p.Warnings, "user config: tasks.provider: jira was removed from nerv") {
		t.Errorf("no removed-provider warning in %q", p.Warnings)
	}
	if again := w.plan(userOnly(w)); !again.Empty() {
		t.Errorf("a second run has changes: %s", migrate.Render(again))
	}
}

// A user file with personal keys only, or seeds already, has nothing to
// move.
func TestUserDefaults_PersonalKeysAndSeedsStay(t *testing.T) {
	w := userWorld(t, "tasks:\n  stale_after_hours: 8\n  providers:\n    teamwork:\n      assignee_id: 7\ndefaults:\n  tasks:\n    provider: teamwork\n", "")
	before := treeHash(t, w.home)
	if p := w.plan(userOnly(w)); !p.Empty() {
		t.Errorf("changes: %s", migrate.Render(p))
	}
	if treeHash(t, w.home) != before {
		t.Error("Compute wrote the home")
	}
}

// Without nerv-task the user file is not changed: its sections stay, and
// the run says so (TestUser_ToolNotInstalledLeavesSection covers the
// warning's wording).
func TestUserDefaults_KeptWithoutTheTools(t *testing.T) {
	text := "tasks:\n  provider: teamwork\ndefaults:\n  tasks:\n    provider: other\n"
	w := userWorld(t, text, "")
	p, _ := w.migrate(userOnly(w))
	if got := w.read(w.userPaths().UserConfig); got != text {
		t.Errorf("user config changed:\n%s", got)
	}
	if !anyContains(p.Warnings, "user config: tasks:, defaults.tasks: kept: nerv-task is not installed") {
		t.Errorf("no warning in %q", p.Warnings)
	}
}

// nerv migrate in a repository whose project file has no tasks.provider
// copies the user's: its seed, or the older user tasks.provider, so a
// repository that relied on it keeps its provider. A second run is a no-op.
func TestRepoSeed_TasksProviderFromTheUser(t *testing.T) {
	for name, user := range map[string]string{
		"seed":   "defaults:\n  tasks:\n    provider: teamwork\n",
		"legacy": "tasks:\n  provider: teamwork\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := userWorld(t, user, "enabled: true\n")
			o := w.options(false)
			p, _ := w.migrate(o)
			got := yamlMap(t, w.read(".ai-workflow/config.yaml"))
			if want := map[string]any{"enabled": true, "tasks": map[string]any{"provider": "teamwork"}}; !reflect.DeepEqual(got, want) {
				t.Errorf("project = %v, want %v", got, want)
			}
			if !anyContains(p.Notes, "tasks.provider: teamwork copied from the user config") {
				t.Errorf("no note in %q", p.Notes)
			}
			if w.read(w.userPaths().UserConfig) != user {
				t.Error("the user config changed without --user")
			}
			if again := w.plan(o); !again.Empty() {
				t.Errorf("a second run has changes: %s", migrate.Render(again))
			}
		})
	}
}

// The project's own tasks.provider wins; nothing is copied.
func TestRepoSeed_ProjectProviderWins(t *testing.T) {
	w := userWorld(t, "defaults:\n  tasks:\n    provider: other\n", "enabled: true\ntasks:\n  provider: teamwork\n")
	before := treeHash(t, w.root, w.home)
	if p := w.plan(w.options(false)); !p.Empty() {
		t.Errorf("changes: %s", migrate.Render(p))
	}
	if treeHash(t, w.root, w.home) != before {
		t.Error("Compute wrote a file")
	}
}
