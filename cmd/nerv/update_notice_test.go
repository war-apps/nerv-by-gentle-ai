package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// notice runs `nerv update-notice` at now and returns its exit code and
// stdout.
func (w *upgradeWorld) notice(now time.Time) (int, string) {
	w.t.Helper()
	w.opts.Now = func() time.Time { return now }
	var stdout, stderr bytes.Buffer
	code := run([]string{"update-notice"}, &stdout, &stderr, w.opts)
	return code, stdout.String()
}

var noticeNow = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// A newer gentle-ai of the supported major is announced, with the command
// that upgrades it and lays NERV back over it.
func TestUpdateNotice_AnnouncesANewerGentleAI(t *testing.T) {
	w := newUpgradeWorld(t, "v8.1.0", defaultReleases...)
	w.withGentleAI("5.3.0", "v5.4.0")
	code, out := w.notice(noticeNow)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"gentle-ai 5.4.0 is available (installed 5.3.0)", "nerv upgrade"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
}

func TestUpdateNotice_SilentCases(t *testing.T) {
	for name, c := range map[string]struct{ installed, latest string }{
		"up to date":           {"5.3.0", "v5.3.0"},
		"newer major":          {"5.3.0", "v6.0.0"},
		"gentle-ai not found":  {"", "v5.4.0"},
		"release lookup fails": {"5.3.0", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "v8.1.0", defaultReleases...)
			w.withGentleAI(c.installed, c.latest)
			if code, out := w.notice(noticeNow); code != 0 || out != "" {
				t.Errorf("exit %d, stdout %q; want 0 and nothing", code, out)
			}
		})
	}
}

// The newest release is looked up at most once a day: a session start
// must not wait on GitHub every time.
func TestUpdateNotice_CachesTheLookupForADay(t *testing.T) {
	w := newUpgradeWorld(t, "v8.1.0", defaultReleases...)
	w.withGentleAI("5.3.0", "v5.4.0")
	w.notice(noticeNow)
	w.gentleLatest = "v5.5.0"
	if _, out := w.notice(noticeNow.Add(23 * time.Hour)); !strings.Contains(out, "gentle-ai 5.4.0 is available") {
		t.Errorf("within a day: %q, want the cached 5.4.0", out)
	}
	if w.gentleRequests != 1 {
		t.Errorf("lookups = %d, want 1 within a day", w.gentleRequests)
	}
	if _, out := w.notice(noticeNow.Add(25 * time.Hour)); !strings.Contains(out, "gentle-ai 5.5.0 is available") {
		t.Errorf("after a day: %q, want 5.5.0", out)
	}
}

// A failed lookup is not retried on every session either.
func TestUpdateNotice_AFailedLookupWaitsADay(t *testing.T) {
	w := newUpgradeWorld(t, "v8.1.0", defaultReleases...)
	w.withGentleAI("5.3.0", "")
	w.notice(noticeNow)
	w.notice(noticeNow.Add(time.Hour))
	if w.gentleRequests != 1 {
		t.Errorf("lookups = %d, want 1", w.gentleRequests)
	}
}
