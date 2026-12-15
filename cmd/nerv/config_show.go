package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/war-apps/nerv-kit-by-gentle-ai/layered"

	"github.com/war-apps/nerv-by-gentle-ai/internal/configure"
	"github.com/war-apps/nerv-by-gentle-ai/internal/paths"
)

const configShowUsage = "usage: nerv config show [--json] [--cwd <dir>] [--config <path>]\n"

// runConfig is the hidden `nerv config`: `show` prints the configuration
// resolved from the global, repository and local config.yaml as JSON
// (values, the layer each came from, warnings), for the plugin's commands
// and the orchestrator to read instead of merging the files themselves.
func runConfig(args []string, stdout, stderr io.Writer, opts options) int {
	if len(args) == 0 || args[0] != "show" {
		fmt.Fprint(stderr, configShowUsage)
		return 2
	}
	fs := flag.NewFlagSet("config show", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Bool("json", true, "")
	cwd := fs.String("cwd", ".", "")
	configOverride := fs.String("config", "", "")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, configShowUsage)
			return 0
		}
		fmt.Fprint(stderr, configShowUsage)
		return 2
	}
	home, err := configure.ResolveHome(opts.Home)
	if err != nil {
		fmt.Fprintf(stderr, "nerv config show: %v\n", err)
		return 1
	}
	if *configOverride == "" {
		if err := paths.Resolve(home).RefusePreviousUser(); err != nil {
			fmt.Fprintf(stderr, "nerv config show: %v\n", err)
			return 1
		}
	}
	p, err := configure.LayeredPaths(context.Background(), opts.Runner, home, *configOverride, *cwd)
	if err == nil && p.Root != "" {
		err = paths.RefusePreviousProject(p.Root)
	}
	if err != nil {
		fmt.Fprintf(stderr, "nerv config show: %v\n", err)
		return 1
	}
	resolved, err := layered.Load(p, configure.Rules())
	if err != nil {
		fmt.Fprintf(stderr, "nerv config show: %v\n", err)
		return 1
	}
	data, err := resolved.JSON()
	if err != nil {
		fmt.Fprintf(stderr, "nerv config show: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%s\n", data)
	return 0
}
