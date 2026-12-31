package nerv_test

import (
	"os"
	"strings"
	"testing"
)

// These guards pin the grilling interview of the FULL test-plan step: Ikari
// injects the grilling skill into Ritsuko's MODE: test-plan launch, Ritsuko
// returns the corner-case questions one round at a time, and Ikari relaunches
// her with the answers until the frontier is empty.

func readProse(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// section returns the text from the heading to the next heading of the same
// or a higher level.
func section(t *testing.T, text, heading string) string {
	t.Helper()
	_, rest, found := strings.Cut(text, heading+"\n")
	if !found {
		t.Fatalf("heading %q not found", heading)
	}
	level := strings.Index(heading, " ")
	for _, line := range strings.Split(rest, "\n") {
		if strings.HasPrefix(line, "#") {
			if n := strings.Index(line, " "); n > 0 && n <= level {
				end := strings.Index(rest, line+"\n")
				return rest[:end]
			}
		}
	}
	return rest
}

func assertContainsAll(t *testing.T, where, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s does not contain %q", where, want)
		}
	}
}

func TestRitsukoTestPlanRunsTheGrillingInterviewInRounds(t *testing.T) {
	mode := section(t, readProse(t, "plugin/agents/ritsuko.md"), "### MODE: test-plan (Phase 2, FULL path)")
	assertContainsAll(t, "ritsuko MODE: test-plan", mode,
		"`grilling`",
		"frontier",
		"#### Round {r}",
		"recommended",
		"never asks the user directly",
		"frontier: empty",
	)
}

func TestIkariInjectsGrillingIntoRitsukoTestPlan(t *testing.T) {
	resolution := section(t, readProse(t, "plugin/skills/nerv-orchestrator/SKILL.md"), "## Skill resolution")
	assertContainsAll(t, "orchestrator Skill resolution", resolution, "`grilling`", "MODE: test-plan")
}

func TestPipelineStepTwoRelaysOneGroupedPromptPerRound(t *testing.T) {
	pipeline := readProse(t, "plugin/skills/nerv-orchestrator/references/pipeline-full.md")
	var row string
	for _, line := range strings.Split(pipeline, "\n") {
		if strings.HasPrefix(line, "| 2. Test plan |") {
			row = line
		}
	}
	if row == "" {
		t.Fatal("pipeline-full.md has no step 2 row")
	}
	assertContainsAll(t, "pipeline-full step 2", row, "one grouped blocking prompt per round", "frontier: empty")
	assertContainsAll(t, "pipeline-full", pipeline, "### Grilling rounds")
}

func TestTestPlanSchemaRecordsQuestionsAndAnswersPerRound(t *testing.T) {
	schema := section(t, readProse(t, "plugin/skills/_shared/nerv-artifacts.md"), "### The test plan (Ritsuko, in the `## Log`)")
	assertContainsAll(t, "test plan schema", schema,
		"### Corner-case questions\n  #### Round 1",
		"### Answers\n  #### Round 1",
		"recommended:",
	)
}
