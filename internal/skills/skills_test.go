package skills_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	nerv "github.com/war-apps/nerv-by-gentle-ai"
	"github.com/war-apps/nerv-by-gentle-ai/internal/skills"
	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"
)

// ---------------------------------------------------------------------------
// LoadManifest / LoadManifestFS — mirrors Read-NervSkillsManifest.
// ---------------------------------------------------------------------------

func TestLoadManifestFS_RealEmbeddedManifest(t *testing.T) {
	manifest, err := skills.LoadManifestFS(nerv.PluginFS())
	if err != nil {
		t.Fatalf("LoadManifestFS() error = %v", err)
	}
	if manifest.Schema != "nerv.skills-manifest/v1" {
		t.Fatalf("Schema = %q, want nerv.skills-manifest/v1", manifest.Schema)
	}
	if len(manifest.Skills) < 15 {
		t.Fatalf("len(Skills) = %d, want >= 15", len(manifest.Skills))
	}

	externalCount := 0
	names := map[string]bool{}
	for _, s := range manifest.Skills {
		names[s.Name] = true
		if s.Kind == skills.KindExternal {
			externalCount++
		}
	}
	if externalCount != 11 {
		t.Fatalf("external count = %d, want 11", externalCount)
	}
	for _, want := range []string{
		"tdd", "playwright-best-practices", "dotnet-best-practices",
		"typescript-best-practices", "best-practices", "solid-principles",
		"clean-code-guard", "hexagonal-architecture", "c4-architecture",
		"grill-me", "grilling",
	} {
		if !names[want] {
			t.Fatalf("manifest missing external skill %q", want)
		}
	}
}

// grill-me only redirects to grilling, which holds the interview method
// Ritsuko applies in MODE: test-plan, so the installer must provide both.
func TestLoadManifestFS_InstallsGrillMeAndGrillingFromMattpocock(t *testing.T) {
	manifest, err := skills.LoadManifestFS(nerv.PluginFS())
	if err != nil {
		t.Fatalf("LoadManifestFS() error = %v", err)
	}
	for _, name := range []string{"grill-me", "grilling"} {
		var found *skills.SkillEntry
		for i := range manifest.Skills {
			if manifest.Skills[i].Name == name {
				found = &manifest.Skills[i]
			}
		}
		if found == nil {
			t.Fatalf("manifest missing %q", name)
		}
		if found.Kind != skills.KindExternal || found.Repo != "mattpocock/skills" || found.Skill != name {
			t.Errorf("%s = %+v, want external mattpocock/skills --skill %s", name, *found, name)
		}
		if strings.Join(found.UsedBy, ",") != "interview" {
			t.Errorf("%s used_by = %v, want [interview]", name, found.UsedBy)
		}
	}
}

func TestLoadManifest_WrongSchemaErrors(t *testing.T) {
	_, err := skills.LoadManifest([]byte(`{ "schema": "wrong-schema/v1", "skills": [] }`))
	if err == nil {
		t.Fatal("LoadManifest() error = nil, want error for wrong schema")
	}
}

func TestLoadManifest_EntryMissingRequiredKeyErrors(t *testing.T) {
	_, err := skills.LoadManifest([]byte(`{ "schema": "nerv.skills-manifest/v1", "skills": [ { "name": "x" } ] }`))
	if err == nil {
		t.Fatal("LoadManifest() error = nil, want error for a missing 'kind' key")
	}
}

func TestLoadManifest_ExternalWithoutRepoErrors(t *testing.T) {
	_, err := skills.LoadManifest([]byte(`{ "schema": "nerv.skills-manifest/v1", "skills": [ { "name": "x", "kind": "external", "used_by": ["a"] } ] }`))
	if err == nil {
		t.Fatal("LoadManifest() error = nil, want error for external kind without repo")
	}
}

func TestLoadManifest_UnknownKindErrors(t *testing.T) {
	_, err := skills.LoadManifest([]byte(`{ "schema": "nerv.skills-manifest/v1", "skills": [ { "name": "x", "kind": "bogus", "used_by": ["a"] } ] }`))
	if err == nil {
		t.Fatal("LoadManifest() error = nil, want error for unknown kind")
	}
}

// ---------------------------------------------------------------------------
// IsInstalled — mirrors Test-NervSkillInstalled.
// ---------------------------------------------------------------------------

func TestIsInstalled_TrueWhenSkillMdPresent(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "present-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# present"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !skills.IsInstalled(dir, "present-skill") {
		t.Fatal("IsInstalled() = false, want true")
	}
}

func TestIsInstalled_FalseWhenSkillMdAbsent(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "empty-skill"), 0o755); err != nil {
		t.Fatal(err)
	}

	if skills.IsInstalled(dir, "empty-skill") {
		t.Fatal("IsInstalled() = true, want false")
	}
}

func TestIsInstalled_FalseWhenDirAbsent(t *testing.T) {
	dir := t.TempDir()

	if skills.IsInstalled(dir, "nonexistent-skill") {
		t.Fatal("IsInstalled() = true, want false")
	}
}

// ---------------------------------------------------------------------------
// Status — mirrors Get-NervSkillsStatus.
// ---------------------------------------------------------------------------

func TestStatus_ComputesActionPerKind(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"tdd", "solid-principles"} {
		skillDir := filepath.Join(dir, n)
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# "+n), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	manifest := &skills.Manifest{Schema: "nerv.skills-manifest/v1", Skills: []skills.SkillEntry{
		{Name: "tdd", Kind: skills.KindExternal, Repo: "mattpocock/skills", Skill: "tdd", UsedBy: []string{"testing"}},
		{Name: "solid-principles", Kind: skills.KindExternal, Repo: "thebushidocollective/han", Skill: "solid-principles", UsedBy: []string{"best-practices"}},
		{Name: "c4-architecture", Kind: skills.KindExternal, Repo: "softaworks/agent-toolkit", UsedBy: []string{"architecture"}},
		{Name: "work-unit-commits", Kind: skills.KindGentleAI, UsedBy: []string{"delivery"}},
		{Name: "security-review", Kind: skills.KindBuiltin, UsedBy: []string{"audit"}},
	}}

	statuses := skills.Status(manifest, dir)
	byName := map[string]skills.SkillStatus{}
	for _, s := range statuses {
		byName[s.Name] = s
	}

	if s := byName["tdd"]; !s.Installed || s.Action != skills.ActionNone {
		t.Fatalf("tdd = %+v, want Installed=true Action=none", s)
	}
	if s := byName["solid-principles"]; !s.Installed || s.Action != skills.ActionNone {
		t.Fatalf("solid-principles = %+v, want Installed=true Action=none", s)
	}
	if s := byName["c4-architecture"]; s.Installed || s.Action != skills.ActionInstall {
		t.Fatalf("c4-architecture = %+v, want Installed=false Action=install", s)
	}
	if s := byName["work-unit-commits"]; s.Installed || s.Action != skills.ActionVerifyGentleAI {
		t.Fatalf("work-unit-commits = %+v, want Installed=false Action=verify-gentle-ai", s)
	}
	if s := byName["security-review"]; s.Action != skills.ActionNone {
		t.Fatalf("security-review.Action = %q, want none", s.Action)
	}
}

// ---------------------------------------------------------------------------
// InstallArgs — mirrors New-NervSkillInstallArgs.
// ---------------------------------------------------------------------------

func TestInstallArgs_WithSkill(t *testing.T) {
	got := skills.InstallArgs("mattpocock/skills", "tdd")
	want := []string{"skills", "add", "mattpocock/skills", "--skill", "tdd", "-g", "-a", "claude-code", "-y"}
	assertStringSlicesEqual(t, got, want)
}

func TestInstallArgs_WithoutSkill(t *testing.T) {
	got := skills.InstallArgs("currents-dev/playwright-best-practices-skill", "")
	want := []string{"skills", "add", "currents-dev/playwright-best-practices-skill", "-g", "-a", "claude-code", "-y"}
	assertStringSlicesEqual(t, got, want)
}

func assertStringSlicesEqual(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// InstallPlan
// ---------------------------------------------------------------------------

func TestInstallPlan_BuildsInstallsAndRemedies(t *testing.T) {
	statuses := []skills.SkillStatus{
		{Name: "tdd", Kind: skills.KindExternal, Installed: true, Action: skills.ActionNone},
		{Name: "c4-architecture", Kind: skills.KindExternal, Repo: "softaworks/agent-toolkit", Skill: "c4-architecture", Installed: false, Action: skills.ActionInstall},
		{Name: "work-unit-commits", Kind: skills.KindGentleAI, Installed: false, Action: skills.ActionVerifyGentleAI},
	}

	plan := skills.InstallPlan(statuses)

	if len(plan.Installs) != 1 || plan.Installs[0].Name != "c4-architecture" {
		t.Fatalf("Installs = %+v, want exactly c4-architecture", plan.Installs)
	}
	wantArgs := []string{"skills", "add", "softaworks/agent-toolkit", "--skill", "c4-architecture", "-g", "-a", "claude-code", "-y"}
	assertStringSlicesEqual(t, plan.Installs[0].Args, wantArgs)

	if len(plan.Remedies) != 1 {
		t.Fatalf("Remedies = %v, want exactly one", plan.Remedies)
	}
	if want := "Remedy: run 'gentle-ai install' (or 'gentle-ai sync') to provide gentle-ai skill 'work-unit-commits'."; plan.Remedies[0] != want {
		t.Fatalf("Remedies[0] = %q, want %q", plan.Remedies[0], want)
	}
}

// ---------------------------------------------------------------------------
// FilterOnly — the -Only unknown-name validation.
// ---------------------------------------------------------------------------

func TestFilterOnly_UnknownNameErrorsWithName(t *testing.T) {
	manifest := &skills.Manifest{Skills: []skills.SkillEntry{{Name: "tdd", Kind: skills.KindExternal, Repo: "x"}}}

	_, err := skills.FilterOnly(manifest, []string{"no-such-skill"})
	if err == nil {
		t.Fatal("FilterOnly() error = nil, want error for an unknown name")
	}
	if got := err.Error(); !contains(got, "no-such-skill") {
		t.Fatalf("error = %q, want it to name the unknown skill", got)
	}
}

func TestFilterOnly_KnownNamesRestrictEntries(t *testing.T) {
	manifest := &skills.Manifest{Skills: []skills.SkillEntry{
		{Name: "tdd", Kind: skills.KindExternal, Repo: "a"},
		{Name: "solid-principles", Kind: skills.KindExternal, Repo: "b"},
	}}

	got, err := skills.FilterOnly(manifest, []string{"tdd"})
	if err != nil {
		t.Fatalf("FilterOnly() error = %v", err)
	}
	if len(got) != 1 || got[0].Name != "tdd" {
		t.Fatalf("FilterOnly() = %+v, want exactly tdd", got)
	}
}

func TestFilterOnly_EmptyReturnsAllEntries(t *testing.T) {
	manifest := &skills.Manifest{Skills: []skills.SkillEntry{
		{Name: "tdd", Kind: skills.KindExternal, Repo: "a"},
		{Name: "solid-principles", Kind: skills.KindExternal, Repo: "b"},
	}}

	got, err := skills.FilterOnly(manifest, nil)
	if err != nil {
		t.Fatalf("FilterOnly() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("FilterOnly() = %+v, want both entries", got)
	}
}

func contains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Install — executes external installs through runner.Runner (FakeRunner).
// ---------------------------------------------------------------------------

func TestInstall_RunsNpxForEachInstallStep(t *testing.T) {
	runner := &runnertest.FakeRunner{Responses: map[string]runnertest.Response{
		"npx": {ExitCode: 0},
	}}
	plan := skills.Plan{Installs: []skills.InstallStep{
		{Name: "tdd", Args: []string{"skills", "add", "mattpocock/skills", "--skill", "tdd", "-g", "-a", "claude-code", "-y"}},
	}}

	result := skills.Install(context.Background(), runner, plan)

	if result.Installed != 1 || result.Failed != 0 {
		t.Fatalf("result = %+v, want Installed=1 Failed=0", result)
	}
	if len(runner.Calls) != 1 || runner.Calls[0].Name != "npx" {
		t.Fatalf("Calls = %+v, want exactly one npx call", runner.Calls)
	}
	if len(runner.Calls[0].Args) != 9 || runner.Calls[0].Args[0] != "skills" {
		t.Fatalf("Calls[0].Args = %v, unexpected", runner.Calls[0].Args)
	}
}

func TestInstall_CountsNonZeroExitAsFailure(t *testing.T) {
	runner := &runnertest.FakeRunner{Responses: map[string]runnertest.Response{
		"npx": {ExitCode: 1},
	}}
	plan := skills.Plan{Installs: []skills.InstallStep{
		{Name: "broken-skill", Args: []string{"skills", "add", "nowhere/nothing", "-g", "-a", "claude-code", "-y"}},
	}}

	result := skills.Install(context.Background(), runner, plan)

	if result.Installed != 0 || result.Failed != 1 || len(result.Failures) != 1 || result.Failures[0] != "broken-skill" {
		t.Fatalf("result = %+v, want one recorded failure for broken-skill", result)
	}
}

// ---------------------------------------------------------------------------
// Run — gentle-ai skills are provided through "gentle-ai sync".
// ---------------------------------------------------------------------------

const syncManifest = `{
  "schema": "nerv.skills-manifest/v1",
  "skills": [
    { "name": "tdd", "kind": "external", "repo": "mattpocock/skills", "skill": "tdd", "used_by": ["testing"] },
    { "name": "branch-pr", "kind": "gentle-ai", "used_by": ["delivery"] },
    { "name": "work-unit-commits", "kind": "gentle-ai", "used_by": ["delivery"] },
    { "name": "security-review", "kind": "builtin", "used_by": ["audit"] }
  ]
}`

const syncCommand = "gentle-ai sync --agents claude-code --skills branch-pr,work-unit-commits"

func syncFS() fstest.MapFS {
	return fstest.MapFS{"skills-manifest.json": {Data: []byte(syncManifest)}}
}

func writeSkill(t *testing.T, dir, name string) {
	t.Helper()
	skillDir := filepath.Join(dir, name)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# "+name), 0o644); err != nil {
		t.Fatal(err)
	}
}

// syncRunner wraps FakeRunner and simulates what a successful
// "gentle-ai sync" does on disk: it writes SKILL.md for each name in provide.
type syncRunner struct {
	*runnertest.FakeRunner
	t       *testing.T
	dir     string
	provide []string
}

func (r *syncRunner) Run(ctx context.Context, name string, args ...string) (string, string, int, error) {
	stdout, stderr, code, err := r.FakeRunner.Run(ctx, name, args...)
	if name == "gentle-ai" && code == 0 && err == nil {
		for _, skill := range r.provide {
			writeSkill(r.t, r.dir, skill)
		}
	}
	return stdout, stderr, code, err
}

func callLines(runner *runnertest.FakeRunner) []string {
	var lines []string
	for _, c := range runner.Calls {
		lines = append(lines, c.Name+" "+strings.Join(c.Args, " "))
	}
	return lines
}

func countCalls(runner *runnertest.FakeRunner, line string) int {
	n := 0
	for _, l := range callLines(runner) {
		if l == line {
			n++
		}
	}
	return n
}

func TestRun_MissingGentleAISkills_RunsSyncOnceWithManifestOrder(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "tdd")
	fake := &runnertest.FakeRunner{}
	runner := &syncRunner{FakeRunner: fake, t: t, dir: dir, provide: []string{"branch-pr", "work-unit-commits"}}

	report, err := skills.Run(context.Background(), runner, syncFS(), dir, skills.Options{ConfirmSync: confirmYes})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if n := countCalls(fake, syncCommand); n != 1 {
		t.Fatalf("sync ran %d times, want exactly once; calls: %s", n, strings.Join(callLines(fake), " | "))
	}
	if len(report.Plan.Remedies) != 0 {
		t.Fatalf("Remedies = %v, want none once sync provided both skills", report.Plan.Remedies)
	}
}

func TestRun_SyncProvidesOnlyOneSkill_KeepsRemedyForTheOther(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "tdd")
	fake := &runnertest.FakeRunner{}
	runner := &syncRunner{FakeRunner: fake, t: t, dir: dir, provide: []string{"branch-pr"}}

	report, err := skills.Run(context.Background(), runner, syncFS(), dir, skills.Options{ConfirmSync: confirmYes})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if len(report.Plan.Remedies) != 1 || !strings.Contains(report.Plan.Remedies[0], "'work-unit-commits'") {
		t.Fatalf("Remedies = %v, want exactly one for work-unit-commits", report.Plan.Remedies)
	}
}

func TestRun_AfterSync_StatusesReflectWhatSyncProvided(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "tdd")
	fake := &runnertest.FakeRunner{}
	runner := &syncRunner{FakeRunner: fake, t: t, dir: dir, provide: []string{"branch-pr"}}

	report, err := skills.Run(context.Background(), runner, syncFS(), dir, skills.Options{ConfirmSync: confirmYes})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	byName := map[string]skills.SkillStatus{}
	for _, s := range report.Statuses {
		byName[s.Name] = s
	}
	if got := byName["branch-pr"]; !got.Installed || got.Action != skills.ActionNone {
		t.Errorf("branch-pr = %+v, want installed with action none after sync provided it", got)
	}
	if got := byName["work-unit-commits"]; got.Installed || got.Action != skills.ActionVerifyGentleAI {
		t.Errorf("work-unit-commits = %+v, want still missing with action verify-gentle-ai", got)
	}
}

func TestRun_FailedSync_KeepsStatusesMissing(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "tdd")
	fake := &runnertest.FakeRunner{Responses: map[string]runnertest.Response{"gentle-ai": {ExitCode: 1}}}

	report, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{ConfirmSync: confirmYes})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	for _, s := range report.Statuses {
		if s.Kind == skills.KindGentleAI && (s.Installed || s.Action != skills.ActionVerifyGentleAI) {
			t.Errorf("%s = %+v, want still missing after a failed sync", s.Name, s)
		}
	}
}

func TestRun_FailedSync_CarriesDiagnosticOutput(t *testing.T) {
	cases := map[string]struct {
		resp runnertest.Response
		want string
	}{
		"stderr of a non-zero exit": {runnertest.Response{ExitCode: 1, Stderr: "boom: no such agent\n"}, "boom: no such agent"},
		"stdout when stderr empty":  {runnertest.Response{ExitCode: 1, Stdout: "sync refused\n"}, "sync refused"},
		"launch error":              {runnertest.Response{Err: errors.New("executable file not found")}, "executable file not found"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeSkill(t, dir, "tdd")
			fake := &runnertest.FakeRunner{Responses: map[string]runnertest.Response{"gentle-ai": tc.resp}}

			report, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{ConfirmSync: confirmYes})
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}

			if report.Sync.Output != tc.want {
				t.Errorf("Sync.Output = %q, want %q", report.Sync.Output, tc.want)
			}
		})
	}
}

func TestSync_LongFailureOutput_KeepsOnlyTheLastTwoLines(t *testing.T) {
	fake := &runnertest.FakeRunner{Responses: map[string]runnertest.Response{
		"gentle-ai": {ExitCode: 1, Stderr: "one\ntwo\n\nthree\nfour\n"},
	}}

	result := skills.Sync(context.Background(), fake, &skills.SyncStep{Skills: []string{"a"}, Args: skills.SyncArgs([]string{"a"})})

	if want := "three\nfour"; result.Output != want {
		t.Errorf("Output = %q, want %q", result.Output, want)
	}
}

func TestSync_Success_HasNoOutput(t *testing.T) {
	fake := &runnertest.FakeRunner{Default: runnertest.Response{Stdout: "all good\n"}}

	result := skills.Sync(context.Background(), fake, &skills.SyncStep{Skills: []string{"a"}, Args: skills.SyncArgs([]string{"a"})})

	if !result.Ran || result.Failed || result.Output != "" {
		t.Errorf("result = %+v, want Ran=true Failed=false Output empty", result)
	}
}

func TestRun_FailedSync_KeepsRemediesWithoutError(t *testing.T) {
	cases := map[string]runnertest.Response{
		"non-zero exit": {ExitCode: 1, Stderr: "boom"},
		"launch error":  {Err: os.ErrNotExist},
	}
	for name, resp := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeSkill(t, dir, "tdd")
			fake := &runnertest.FakeRunner{Responses: map[string]runnertest.Response{"gentle-ai": resp}}

			report, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{ConfirmSync: confirmYes})
			if err != nil {
				t.Fatalf("Run() error = %v, want nil when the sync fails", err)
			}

			if n := countCalls(fake, syncCommand); n != 1 {
				t.Fatalf("sync ran %d times, want once; calls: %s", n, strings.Join(callLines(fake), " | "))
			}
			if len(report.Plan.Remedies) != 2 {
				t.Fatalf("Remedies = %v, want both gentle-ai skills still remedied", report.Plan.Remedies)
			}
			if !report.Sync.Ran || !report.Sync.Failed {
				t.Fatalf("Sync = %+v, want Ran=true Failed=true", report.Sync)
			}
		})
	}
}

func TestRun_SuccessfulSync_ReportsRanWithoutFailure(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "tdd")
	fake := &runnertest.FakeRunner{}
	runner := &syncRunner{FakeRunner: fake, t: t, dir: dir, provide: []string{"branch-pr", "work-unit-commits"}}

	report, err := skills.Run(context.Background(), runner, syncFS(), dir, skills.Options{ConfirmSync: confirmYes})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !report.Sync.Ran || report.Sync.Failed {
		t.Fatalf("Sync = %+v, want Ran=true Failed=false", report.Sync)
	}
}

func TestRun_NothingMissing_NoSync(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"tdd", "branch-pr", "work-unit-commits"} {
		writeSkill(t, dir, n)
	}
	fake := &runnertest.FakeRunner{}

	report, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{ConfirmSync: confirmYes})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	for _, l := range callLines(fake) {
		if strings.HasPrefix(l, "gentle-ai ") {
			t.Fatalf("unexpected gentle-ai call %q", l)
		}
	}
	if report.Plan.Sync != nil || report.Sync.Ran {
		t.Fatalf("Plan.Sync = %+v, Sync = %+v, want no sync planned or run", report.Plan.Sync, report.Sync)
	}
}

func TestRun_OnlyExternalMissing_NoSync(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "branch-pr")
	writeSkill(t, dir, "work-unit-commits")
	fake := &runnertest.FakeRunner{}

	if _, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{ConfirmSync: confirmYes}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if n := countCalls(fake, "npx skills add mattpocock/skills --skill tdd -g -a claude-code -y"); n != 1 {
		t.Fatalf("npx install ran %d times, want once; calls: %s", n, strings.Join(callLines(fake), " | "))
	}
	for _, l := range callLines(fake) {
		if strings.HasPrefix(l, "gentle-ai ") {
			t.Fatalf("unexpected gentle-ai call %q", l)
		}
	}
}

func TestRun_OnlyRestrictsSyncToSelectedSkills(t *testing.T) {
	dir := t.TempDir()
	fake := &runnertest.FakeRunner{}

	report, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{Only: []string{"work-unit-commits"}, ConfirmSync: confirmYes})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if n := countCalls(fake, "gentle-ai sync --agents claude-code --skills work-unit-commits"); n != 1 {
		t.Fatalf("calls: %s", strings.Join(callLines(fake), " | "))
	}
	if len(report.Plan.Remedies) != 1 || !strings.Contains(report.Plan.Remedies[0], "'work-unit-commits'") {
		t.Fatalf("Remedies = %v, want only the selected skill's remedy after the sync", report.Plan.Remedies)
	}
}

func TestRun_DryRun_PlansSyncWithoutRunningIt(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "tdd")
	fake := &runnertest.FakeRunner{}

	report, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{DryRun: true})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if len(fake.Calls) != 0 {
		t.Fatalf("DryRun made calls: %s", strings.Join(callLines(fake), " | "))
	}
	if report.Plan.Sync == nil {
		t.Fatal("Plan.Sync = nil, want the sync planned")
	}
	if got := "gentle-ai " + strings.Join(report.Plan.Sync.Args, " "); got != syncCommand {
		t.Fatalf("Plan.Sync command = %q, want %q", got, syncCommand)
	}
	if report.Sync.Ran {
		t.Fatalf("Sync = %+v, want not run in DryRun", report.Sync)
	}
}

// ---------------------------------------------------------------------------
// Run — the sync needs a confirmation.
// ---------------------------------------------------------------------------

func confirmYes([]string) bool { return true }

func TestRun_NilConfirmSync_NeverSyncs_KeepsRemedies(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "tdd")
	fake := &runnertest.FakeRunner{}

	report, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if n := countCalls(fake, syncCommand); n != 0 {
		t.Fatalf("sync ran %d times without a confirmation hook, want 0", n)
	}
	if len(report.Plan.Remedies) != 2 {
		t.Fatalf("Remedies = %v, want both gentle-ai skills remedied", report.Plan.Remedies)
	}
	if report.Sync.Ran || report.Sync.Declined {
		t.Fatalf("Sync = %+v, want neither Ran nor Declined without a hook", report.Sync)
	}
}

func TestRun_DeclinedConfirmSync_SkipsSyncAndReportsDeclined(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "tdd")
	fake := &runnertest.FakeRunner{}
	var asked []string
	decline := func(names []string) bool {
		asked = names
		return false
	}

	report, err := skills.Run(context.Background(), fake, syncFS(), dir, skills.Options{ConfirmSync: decline})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if strings.Join(asked, ",") != "branch-pr,work-unit-commits" {
		t.Errorf("ConfirmSync asked about %v, want the missing skills in manifest order", asked)
	}
	if n := countCalls(fake, syncCommand); n != 0 {
		t.Fatalf("sync ran %d times after a decline, want 0", n)
	}
	if !report.Sync.Declined || report.Sync.Ran {
		t.Fatalf("Sync = %+v, want Declined=true Ran=false", report.Sync)
	}
	if len(report.Plan.Remedies) != 2 {
		t.Fatalf("Remedies = %v, want both kept after a decline", report.Plan.Remedies)
	}
}

func TestRun_NothingMissing_NeverAsksForConfirmation(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"tdd", "branch-pr", "work-unit-commits"} {
		writeSkill(t, dir, n)
	}
	asked := false

	_, err := skills.Run(context.Background(), &runnertest.FakeRunner{}, syncFS(), dir, skills.Options{ConfirmSync: func([]string) bool {
		asked = true
		return true
	}})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if asked {
		t.Error("ConfirmSync was called with no gentle-ai skill missing")
	}
}

func TestRun_DryRun_NeverAsksForConfirmation(t *testing.T) {
	dir := t.TempDir()
	asked := false

	_, err := skills.Run(context.Background(), &runnertest.FakeRunner{}, syncFS(), dir, skills.Options{DryRun: true, ConfirmSync: func([]string) bool {
		asked = true
		return true
	}})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if asked {
		t.Error("ConfirmSync was called in DryRun")
	}
}

func TestSyncPrompt_NamesSkillsAndWarnsAboutManagedFiles(t *testing.T) {
	prompt := skills.SyncPrompt([]string{"branch-pr", "work-unit-commits"})

	for _, want := range []string{"branch-pr", "work-unit-commits", "gentle-ai sync", "managed files", "~/.claude/CLAUDE.md"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt %q lacks %q", prompt, want)
		}
	}
}

// ---------------------------------------------------------------------------
// RenderSync — the one rendering of the sync outcome.
// ---------------------------------------------------------------------------

func renderReport(report skills.Report) string {
	var b strings.Builder
	skills.RenderSync(&b, report)
	return b.String()
}

func TestRenderSync_Success_PrintsOnlyTheSyncLine(t *testing.T) {
	step := &skills.SyncStep{Skills: []string{"branch-pr"}, Args: skills.SyncArgs([]string{"branch-pr"})}
	got := renderReport(skills.Report{Plan: skills.Plan{Sync: step}, Sync: skills.SyncResult{Ran: true}})

	if want := "-> gentle-ai sync --agents claude-code --skills branch-pr\n"; got != want {
		t.Errorf("render = %q, want %q", got, want)
	}
}

func TestRenderSync_Failure_PrintsWarningWithIndentedDiagnostic(t *testing.T) {
	step := &skills.SyncStep{Skills: []string{"branch-pr"}, Args: skills.SyncArgs([]string{"branch-pr"})}
	got := renderReport(skills.Report{Plan: skills.Plan{Sync: step}, Sync: skills.SyncResult{Ran: true, Failed: true, Output: "three\nfour"}})

	want := "-> gentle-ai sync --agents claude-code --skills branch-pr\n" +
		"Warning: gentle-ai sync failed; the gentle-ai skills may still be missing.\n" +
		"  three\n  four\n"
	if got != want {
		t.Errorf("render = %q, want %q", got, want)
	}
}

func TestRenderSync_Declined_PrintsOneSkippedLine(t *testing.T) {
	step := &skills.SyncStep{Skills: []string{"branch-pr"}, Args: skills.SyncArgs([]string{"branch-pr"})}
	got := renderReport(skills.Report{Plan: skills.Plan{Sync: step}, Sync: skills.SyncResult{Declined: true}})

	if !strings.HasPrefix(got, "gentle-ai sync skipped") || strings.Count(got, "\n") != 1 {
		t.Errorf("render = %q, want exactly one line starting with 'gentle-ai sync skipped'", got)
	}
}

func TestRenderSync_NothingHappened_PrintsNothing(t *testing.T) {
	if got := renderReport(skills.Report{}); got != "" {
		t.Errorf("render = %q, want empty", got)
	}
}
