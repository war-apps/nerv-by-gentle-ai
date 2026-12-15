package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/war-apps/nerv-kit-by-gentle-ai/selfupgrade"

	"github.com/war-apps/nerv-by-gentle-ai/internal/configure"
	"github.com/war-apps/nerv-by-gentle-ai/internal/gentleai"
)

// updateCheckInterval is how often update-notice looks up gentle-ai's
// newest release; in between it answers from its cache.
const updateCheckInterval = 24 * time.Hour

// updateLookupTimeout bounds the lookup: the SessionStart hook that runs
// update-notice has 10 seconds in all.
const updateLookupTimeout = 5 * time.Second

// updateCheck is update-notice's cache, ~/.nerv/update-check.json.
type updateCheck struct {
	CheckedAt      time.Time `json:"checked_at"`
	GentleAILatest string    `json:"gentle_ai_latest,omitempty"`
}

// runUpdateNotice is the hidden `nerv update-notice` the SessionStart hook
// runs in a NERV-enabled repository: one line when gentle-ai has a newer
// release of the major NERV supports, nothing otherwise. The newest
// release is looked up at most once a day (a failed lookup too). It never
// fails: it always exits 0 and prints nothing on any error.
func runUpdateNotice(_ []string, stdout, _ io.Writer, opts options) int {
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	ctx := context.Background()
	pre := gentleai.CheckPreflight(ctx, opts.Runner)
	if pre.Version == "" || gentleai.Major(pre.Version) > gentleai.SupportedMajor {
		return 0
	}
	home, err := configure.ResolveHome(opts.Home)
	if err != nil {
		return 0
	}
	path := filepath.Join(home, ".nerv", "update-check.json")
	var cache updateCheck
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &cache)
	}
	if now().Sub(cache.CheckedAt) >= updateCheckInterval || now().Before(cache.CheckedAt) {
		cache.CheckedAt = now()
		if latest, err := lookupGentleAILatest(ctx, opts); err == nil {
			cache.GentleAILatest = latest
		}
		if data, err := json.Marshal(cache); err == nil {
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			_ = os.WriteFile(path, data, 0o644)
		}
	}
	latest := cache.GentleAILatest
	if latest == "" || gentleai.Major(latest) != gentleai.SupportedMajor || !selfupgrade.IsNewer(latest, pre.Version) {
		return 0
	}
	fmt.Fprintf(stdout, "gentle-ai %s is available (installed %s). Tell the user once: run `nerv upgrade` (outside this session) to upgrade gentle-ai and lay NERV back over it, then restart Claude Code.\n",
		strings.TrimPrefix(latest, "v"), pre.Version)
	return 0
}

// lookupGentleAILatest is gentle-ai's newest stable release, within
// updateLookupTimeout.
func lookupGentleAILatest(ctx context.Context, opts options) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, updateLookupTimeout)
	defer cancel()
	client := selfupgrade.Client{HTTP: opts.HTTPClient, APIBase: opts.GentleAIAPIBase}
	if client.HTTP == nil {
		client.HTTP = &http.Client{Timeout: updateLookupTimeout}
	}
	if client.APIBase == "" {
		client.APIBase = gentleAIAPIBase
	}
	return client.Resolve(ctx, selfupgrade.Stable)
}
