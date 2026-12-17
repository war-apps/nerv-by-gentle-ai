package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/war-apps/nerv-by-gentle-ai/internal/configure"
	"github.com/war-apps/nerv-by-gentle-ai/internal/migrate"
	"github.com/war-apps/nerv-kit-by-gentle-ai/aiworkflow"
)

// migrateNoticeTimeout bounds migrate-notice, tools' checks included: the
// SessionStart hook that runs it has 10 seconds in all.
var migrateNoticeTimeout = 3 * time.Second

// repoCleanupPending names, relative to top, the repository files nerv
// migrate would clean up: nerv's own config.yaml, and each installed
// tool's file with keys to clean up. Any error gives nil.
func repoCleanupPending(ctx context.Context, opts options, home, top string) []string {
	o := migrate.Options{RepoRoot: top, Home: home, Now: opts.Now()}
	tools := lookUpTools(ctx, opts, home)
	setToolFileTargets(tools, home, &o)
	plan, err := migrate.Compute(o)
	if err != nil {
		return nil
	}
	var names []string
	if !plan.Empty() || plan.LegacyReleaseRepo {
		names = append(names, ".ai-workflow/config.yaml")
	}
	for _, p := range pendingToolMigrations(ctx, opts, tools, top) {
		rel, err := filepath.Rel(top, aiworkflow.ProjectConfigPath(top, p.file))
		if err != nil {
			return nil
		}
		names = append(names, filepath.ToSlash(rel))
	}
	return names
}

// runMigrateNotice is the hidden `nerv migrate-notice` the SessionStart
// hook runs in a NERV-enabled repository: one line, telling the session
// to offer nerv migrate, when the repository's configuration needs a
// clean-up; nothing otherwise. It never fails: it always exits 0 and
// prints nothing on any error or timeout.
func runMigrateNotice(_ []string, stdout, _ io.Writer, opts options) int {
	ctx, cancel := context.WithTimeout(context.Background(), migrateNoticeTimeout)
	defer cancel()
	home, err := configure.ResolveHome(opts.Home)
	if err != nil {
		return 0
	}
	top, err := gitTopLevel(ctx, opts.Runner, ".")
	if err != nil {
		return 0
	}
	names := repoCleanupPending(ctx, opts, home, top)
	if len(names) == 0 || ctx.Err() != nil {
		return 0
	}
	fmt.Fprintf(stdout, "This repository's configuration needs a clean-up (%s): offer the user nerv migrate (nerv migrate --dry-run shows its steps; the user runs nerv migrate in a terminal, where each tool asks before moving a personal key).\n", strings.Join(names, ", "))
	return 0
}
