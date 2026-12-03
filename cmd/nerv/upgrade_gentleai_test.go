package main

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/war-apps/nerv-kit-by-gentle-ai/runner/runnertest"
)

// withGentleAI makes "gentle-ai --version" print version ("" leaves
// gentle-ai off PATH) and serves latest as gentle-ai's newest release.
func (w *upgradeWorld) withGentleAI(version, latest string) {
	runner := &runnertest.FakeRunner{}
	if version != "" {
		runner.Responses = map[string]runnertest.Response{"gentle-ai --version": {Stdout: "gentle-ai " + version + "\n"}}
	}
	w.opts.Runner = runner
	w.gentleLatest = latest
}

// gentleAIUpgradeReaches makes "gentle-ai --version" print version once
// "gentle-ai upgrade gentle-ai" has run, like a real upgrade would.
func (w *upgradeWorld) gentleAIUpgradeReaches(version string) {
	runner := w.opts.Runner.(*runnertest.FakeRunner)
	next := w.opts.RunBinary
	w.opts.RunBinary = func(ctx context.Context, bin string, args []string, stdout, stderr io.Writer) (int, error) {
		if bin == "gentle-ai" && strings.Join(args, " ") == "upgrade gentle-ai" {
			runner.Responses["gentle-ai --version"] = runnertest.Response{Stdout: "gentle-ai " + version + "\n"}
		}
		return next(ctx, bin, args, stdout, stderr)
	}
}

// An upgrade that leaves gentle-ai on its older major (gentle-ai printed
// manual steps and exited 0) is not synced: sync would run the old binary.
func TestUpgrade_GentleAIOlderMajorUpgradeDidNotReachSupportedMajor(t *testing.T) {
	w := newUpgradeWorld(t, "v5.1.0", defaultReleases...)
	w.withGentleAI("4.6.0", "v5.1.0")
	code, out, errOut := w.upgrade()
	if code != 1 {
		t.Fatalf("exit %d, want 1 (the gentle-ai upgrade did not take)\n%s", code, out)
	}
	if got := w.gentleCalls(); !reflect.DeepEqual(got, []string{"upgrade gentle-ai"}) {
		t.Errorf("gentle-ai runs = %v, want only the upgrade", got)
	}
	if want := "gentle-ai is still 4.6.0 after gentle-ai upgrade gentle-ai"; !strings.Contains(out+errOut, want) {
		t.Errorf("output lacks %q:\nstdout:\n%s\nstderr:\n%s", want, out, errOut)
	}
}

// gentleCalls are the gentle-ai runs, as their argument lines.
func (w *upgradeWorld) gentleCalls() []string {
	var calls []string
	for _, c := range w.installs {
		if c.Bin == "gentle-ai" {
			calls = append(calls, strings.Join(c.Args, " "))
		}
	}
	return calls
}

// nervInstalls are the runs of a nerv binary's install.
func (w *upgradeWorld) nervInstalls() []installCall {
	var calls []installCall
	for _, c := range w.installs {
		if c.Bin != "gentle-ai" {
			calls = append(calls, c)
		}
	}
	return calls
}

var gentleUpgradeCalls = []string{"upgrade gentle-ai", "sync"}

// An older gentle-ai major (4.x) is upgraded across majors when the newest
// release is 5.x: gentle-ai upgrade derives the new module path itself.
func TestUpgrade_GentleAIOlderMajorIsUpgraded(t *testing.T) {
	w := newUpgradeWorld(t, "v5.1.0", defaultReleases...)
	w.withGentleAI("4.6.0", "v5.1.0")
	w.gentleAIUpgradeReaches("5.1.0")
	code, out, errOut := w.upgrade()
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}
	if got := w.gentleCalls(); !reflect.DeepEqual(got, gentleUpgradeCalls) {
		t.Errorf("gentle-ai runs = %v, want %v", got, gentleUpgradeCalls)
	}
	for _, line := range []string{
		"gentle-ai: installed 4.6.0, newest release v5.1.0\n",
		"Upgrading gentle-ai to v5.1.0: gentle-ai upgrade gentle-ai\n",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("stdout lacks %q:\n%s", line, out)
		}
	}
}

// A newer gentle-ai release of the same major version (5.x) is installed
// with gentle-ai upgrade and synced, and nerv's install runs again, even
// when nerv itself is up to date.
func TestUpgrade_GentleAISameMajorIsUpgraded(t *testing.T) {
	w := newUpgradeWorld(t, "v5.1.0", defaultReleases...)
	w.withGentleAI("5.0.0", "v5.1.0")
	code, out, errOut := w.upgrade()
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}
	if got := w.gentleCalls(); !reflect.DeepEqual(got, gentleUpgradeCalls) {
		t.Errorf("gentle-ai runs = %v, want %v", got, gentleUpgradeCalls)
	}
	want := []installCall{skippingGentleAIInstall(w.exe, "--no-configure")}
	if got := w.nervInstalls(); len(got) != 1 || got[0].Bin != w.exe || !reflect.DeepEqual(got, want) {
		t.Errorf("nerv installs = %+v, want %+v", got, want)
	}
	if w.binary() != oldBinary {
		t.Errorf("nerv binary changed although it is up to date")
	}
	for _, line := range []string{
		"gentle-ai: installed 5.0.0, newest release v5.1.0\n",
		"Upgrading gentle-ai to v5.1.0: gentle-ai upgrade gentle-ai\n",
		"Running: gentle-ai sync\n",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("stdout lacks %q:\n%s", line, out)
		}
	}
}

// When nerv is replaced too, gentle-ai is upgraded before the new binary's
// install runs, so that install sees the new gentle-ai.
func TestUpgrade_GentleAIUpgradedBeforeNewInstall(t *testing.T) {
	w := newUpgradeWorld(t, "v5.0.0", defaultReleases...)
	w.withGentleAI("5.0.0", "v5.1.0")
	code, out, errOut := w.upgrade()
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}
	want := []installCall{{Bin: "gentle-ai", Args: []string{"upgrade", "gentle-ai"}}, {Bin: "gentle-ai", Args: []string{"sync"}}, skippingGentleAIInstall(w.exe, "--no-configure")}
	if !reflect.DeepEqual(w.installs, want) {
		t.Errorf("runs = %+v, want %+v", w.installs, want)
	}
	if got := w.binary(); got != newBinaryFor("v5.1.0") {
		t.Errorf("binary = %q, want v5.1.0", got)
	}
}

// S5: gentle-ai is upgraded exactly once per nerv upgrade, even though the
// install this launches (S4) would otherwise upgrade it again on its own
// — --skip-gentle-ai-upgrade (asserted above via skippingGentleAIInstall)
// is what prevents that second run.
func TestUpgrade_GentleAIUpgradedExactlyOnce(t *testing.T) {
	w := newUpgradeWorld(t, "v5.0.0", defaultReleases...)
	w.withGentleAI("5.0.0", "v5.1.0")
	code, out, errOut := w.upgrade()
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}
	if got := w.gentleCalls(); !reflect.DeepEqual(got, gentleUpgradeCalls) {
		t.Errorf("gentle-ai runs = %v, want exactly one upgrade and sync (no double upgrade): %v", got, gentleUpgradeCalls)
	}
}

// A gentle-ai release of another major version is never installed: NERV
// supports 5.x only. gentle-ai already up to date is left alone too.
func TestUpgrade_GentleAINotUpgraded(t *testing.T) {
	tests := []struct{ name, installed, latest, line string }{
		{"new major", "5.0.0", "v6.0.0", "gentle-ai v6.0.0 is a new major version: NERV v5.1.0 supports gentle-ai 5.x, so gentle-ai stays on 5.0.0.\n"},
		{"older major, latest is a newer major", "4.6.0", "v6.0.0", "gentle-ai v6.0.0 is a new major version: NERV v5.1.0 supports gentle-ai 5.x, so gentle-ai stays on 4.6.0.\n"},
		{"up to date", "5.0.0", "v5.0.0", "gentle-ai 5.0.0 is up to date.\n"},
		{"newer than latest", "5.1.0", "v5.0.0", "gentle-ai 5.1.0 is up to date.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newUpgradeWorld(t, "v5.1.0", defaultReleases...)
			w.withGentleAI(tt.installed, tt.latest)
			code, out, errOut := w.upgrade()
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
			}
			if !strings.Contains(out, tt.line) {
				t.Errorf("stdout lacks %q:\n%s", tt.line, out)
			}
			if got := w.gentleCalls(); len(got) != 0 {
				t.Errorf("gentle-ai runs = %v, want none", got)
			}
			w.assertUntouched()
		})
	}
}

// Without gentle-ai on PATH, or with a gentle-ai newer than 5.x, nerv
// upgrade does not ask for gentle-ai's releases and runs no gentle-ai.
func TestUpgrade_GentleAISkipped(t *testing.T) {
	tests := []struct{ name, installed, line string }{
		{"not on PATH", "", "gentle-ai is not on PATH; not upgrading it. NERV needs gentle-ai 5.x: https://github.com/Gentleman-Programming/gentle-ai\n"},
		{"newer major", "6.0.0", "gentle-ai 6.0.0 is not 5.x, the major version NERV supports; not upgrading it. Install gentle-ai 5.x: https://github.com/Gentleman-Programming/gentle-ai\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newUpgradeWorld(t, "v5.1.0", defaultReleases...)
			w.withGentleAI(tt.installed, "v5.1.0")
			code, out, errOut := w.upgrade()
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
			}
			if !strings.Contains(out, tt.line) {
				t.Errorf("stdout lacks %q:\n%s", tt.line, out)
			}
			if w.gentleRequests != 0 {
				t.Errorf("asked gentle-ai's releases %d time(s), want none", w.gentleRequests)
			}
			w.assertUntouched()
		})
	}
}

// A failed gentle-ai upgrade or release lookup is reported on stderr and
// exits 1, but the nerv upgrade still finishes: the new binary's install
// runs. A failed gentle-ai upgrade runs no sync.
func TestUpgrade_GentleAIFailure(t *testing.T) {
	t.Run("upgrade fails", func(t *testing.T) {
		w := newUpgradeWorld(t, "v5.0.0", defaultReleases...)
		w.withGentleAI("5.0.0", "v5.1.0")
		w.gentleRC = map[string]int{"upgrade gentle-ai": 3}
		code, out, errOut := w.upgrade()
		if code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		if want := "nerv upgrade: gentle-ai: gentle-ai upgrade gentle-ai exited 3\n"; errOut != want {
			t.Errorf("stderr = %q, want %q", errOut, want)
		}
		if got := w.gentleCalls(); !reflect.DeepEqual(got, []string{"upgrade gentle-ai"}) {
			t.Errorf("gentle-ai runs = %v, want only the upgrade", got)
		}
		if got := w.nervInstalls(); len(got) != 1 {
			t.Errorf("nerv installs = %+v, want the new binary's install", got)
		}
	})
	t.Run("sync fails", func(t *testing.T) {
		w := newUpgradeWorld(t, "v5.1.0", defaultReleases...)
		w.withGentleAI("5.0.0", "v5.1.0")
		w.gentleRC = map[string]int{"sync": 2}
		code, out, errOut := w.upgrade()
		if code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		if want := "nerv upgrade: gentle-ai: gentle-ai sync exited 2\n"; errOut != want {
			t.Errorf("stderr = %q, want %q", errOut, want)
		}
		if got := w.nervInstalls(); len(got) != 1 || got[0].Bin != w.exe {
			t.Errorf("nerv installs = %+v, want the running binary's install", got)
		}
	})
	t.Run("release lookup fails", func(t *testing.T) {
		w := newUpgradeWorld(t, "v5.1.0", defaultReleases...)
		w.withGentleAI("5.0.0", "")
		code, out, errOut := w.upgrade()
		if code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		if !strings.HasPrefix(errOut, "nerv upgrade: gentle-ai: ") {
			t.Errorf("stderr = %q, want the gentle-ai error", errOut)
		}
		w.assertUntouched()
	})
}
