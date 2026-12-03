// Package gentleai detects the gentle-ai CLI (presence, version, the 5.x
// preflight rule) and reads its claude_phase_assignments state, without
// ever touching a real process or the real home directory outside a
// caller-supplied runner.Runner / path.
package gentleai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/war-apps/nerv-by-gentle-ai/internal/config"
	"github.com/war-apps/nerv-kit-by-gentle-ai/runner"
)

// Preflight is the result of checking gentle-ai's presence and version.
// Found means "gentle-ai --version" produced any non-blank output at all
// — even when that output has no parseable MAJOR.MINOR.PATCH token, in
// which case Version stays empty. OK means the parsed major version is
// SupportedMajor (NERV requires gentle-ai 5.x; tested against TestedVersion).
type Preflight struct {
	Found   bool
	Version string
	OK      bool
}

// ToolStatus is the presence-only status of a tool located via PATH
// (engram, claude — the -Print prerequisites shape never reports a
// version for these).
type ToolStatus struct {
	Found bool
}

// PrerequisitesStatus is -Print's `prerequisites` shape.
type PrerequisitesStatus struct {
	GentleAI Preflight
	Engram   ToolStatus
	Claude   ToolStatus
}

var versionRe = regexp.MustCompile(`\d+\.\d+\.\d+`)

// CheckPreflight runs "gentle-ai --version" through runner and computes
// the Preflight result: Found, its parsed Version (when parseable), and
// whether it satisfies NERV's SupportedMajor requirement.
func CheckPreflight(ctx context.Context, runner runner.Runner) Preflight {
	line, found := firstOutputLine(ctx, runner)
	if !found {
		return Preflight{}
	}

	match := versionRe.FindString(line)
	if match == "" {
		return Preflight{Found: true}
	}

	return Preflight{Found: true, Version: match, OK: Major(match) == SupportedMajor}
}

// SupportedMajor is the gentle-ai major version NERV supports.
const SupportedMajor = 5

// TestedVersion is the gentle-ai release this NERV release was tested
// against.
const TestedVersion = "5.1.0"

// UpgradeHint is the manual upgrade command for a gentle-ai older than
// SupportedMajor, or "" for any other version. nerv install and nerv
// upgrade already try `gentle-ai upgrade gentle-ai` across majors; the
// hint is the fallback when gentle-ai is still on the older major after
// that (a failed upgrade, or a gentle-ai too old to derive the new module
// path), so it names the new module path explicitly.
func UpgradeHint(version string) string {
	major := Major(version)
	if major == 0 || major >= SupportedMajor {
		return ""
	}
	return fmt.Sprintf("  Upgrade: go install github.com/gentleman-programming/gentle-ai/v%d/cmd/gentle-ai@latest (or: brew upgrade gentle-ai), then: gentle-ai sync.", SupportedMajor)
}

// Major is the major version of a version such as "4.2.0" or "v4.2.0";
// 0 when it has none.
func Major(version string) int {
	return majorOf(strings.TrimPrefix(version, "v"))
}

func majorOf(semver string) int {
	major, _ := strconv.Atoi(strings.SplitN(semver, ".", 2)[0])
	return major
}

// firstOutputLine runs "gentle-ai --version" and returns the first
// non-blank line of its combined stdout/stderr output (mirroring the
// PowerShell preflight's `2>&1 | Select-Object -First 1`), and whether any
// such line exists at all. A launch failure (runner err != nil) always
// reports found=false, matching the script's try/catch around a missing
// executable.
func firstOutputLine(ctx context.Context, runner runner.Runner) (line string, found bool) {
	stdout, stderr, _, err := runner.Run(ctx, "gentle-ai", "--version")
	if err != nil {
		return "", false
	}

	line = firstLine(stdout)
	if strings.TrimSpace(line) == "" {
		line = firstLine(stderr)
	}
	return line, strings.TrimSpace(line) != ""
}

func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return s[:i]
	}
	return s
}

// PhaseAssignments reads path (typically ~/.gentle-ai/state.json) and
// returns its claude_phase_assignments map as phase -> config.PhaseAssignment.
// A missing file returns an empty map with no error; malformed JSON
// returns an error. Mirrors the state-file half of
// Resolve-NervModelAssignments.
func PhaseAssignments(path string) (map[string]config.PhaseAssignment, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return map[string]config.PhaseAssignment{}, nil
		}
		return nil, err
	}

	var state struct {
		ClaudePhaseAssignments map[string]struct {
			Model  string `json:"model"`
			Effort string `json:"effort"`
		} `json:"claude_phase_assignments"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	result := make(map[string]config.PhaseAssignment, len(state.ClaudePhaseAssignments))
	for phase, entry := range state.ClaudePhaseAssignments {
		result[phase] = config.PhaseAssignment{Model: entry.Model, Effort: entry.Effort}
	}
	return result, nil
}

// Prerequisites computes -Print's `prerequisites` shape: gentle-ai's
// version preflight via runner, plus engram/claude's plain PATH presence
// via lookPath. Mirrors Get-NervPrerequisitesStatus.
func Prerequisites(ctx context.Context, runner runner.Runner, lookPath func(name string) (string, error)) PrerequisitesStatus {
	_, engramErr := lookPath("engram")
	_, claudeErr := lookPath("claude")

	return PrerequisitesStatus{
		GentleAI: CheckPreflight(ctx, runner),
		Engram:   ToolStatus{Found: engramErr == nil},
		Claude:   ToolStatus{Found: claudeErr == nil},
	}
}
