package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/war-apps/nerv-kit-by-gentle-ai/layered"

	"github.com/war-apps/nerv-by-gentle-ai/internal/configure"
	"github.com/war-apps/nerv-by-gentle-ai/internal/paths"
	"github.com/war-apps/nerv-by-gentle-ai/internal/wizard"
	"github.com/war-apps/nerv-by-gentle-ai/internal/workflowconfig"
)

const configureUsage = `Usage: nerv configure [flags]

With no mode flag, runs the interactive setup wizard (when stdin is a
terminal, or when --answers is given):
  --answers <file>          Drive the wizard from a file, one answer per
                             line (blank line = keep the current value)
                             instead of prompting
  --skip-skills             Skip the required-skills install offer
  --skip-models             Skip the per-role models editor
  --skip-repos              Skip the repository init loop
  --no-refresh              Skip the closing apply-models/cache-refresh step

Otherwise, exactly one mode flag is required:
  --print                   Print the current configuration as JSON
  --set key=value           Set a managed config key (repeatable)
  --set-model role=spec     Set a role's model/effort override (repeatable);
                             spec is model[/effort], from:<phase>, or default
  --init-repo <path>        Initialize a repository for NERV

With --init-repo:
  --repo-base <branch>      Base branch override

With --set or --print:
  --scope global|repo|local Which config.yaml to use (default global): the
                             global file, the repository's
                             .ai-workflow/config.yaml (shared), or its
                             .ai-workflow/config.local.yaml (only you; git
                             ignores it). repo and local need a repository
                             initialized for NERV.
  --cwd <dir>               A directory inside the repository (default ".")

Other flags:
  --json                    Print the result as JSON (ignored by --print, which always does)
  --config <path>           Override the user-scope config.yaml path
`

// stringList is a repeatable string flag: each --flag value appends an
// entry instead of replacing the previous one, giving --set/--set-model
// their documented "repeatable" behavior.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func runConfigure(args []string, stdout, stderr io.Writer, opts options) int {
	fs := flag.NewFlagSet("configure", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	printMode := fs.Bool("print", false, "")
	var setArgs stringList
	fs.Var(&setArgs, "set", "")
	var setModelArgs stringList
	fs.Var(&setModelArgs, "set-model", "")
	initRepo := fs.String("init-repo", "", "")
	repoBase := fs.String("repo-base", "", "")
	jsonOut := fs.Bool("json", false, "")
	configOverride := fs.String("config", "", "")
	answersFile := fs.String("answers", "", "")
	skipSkills := fs.Bool("skip-skills", false, "")
	skipModels := fs.Bool("skip-models", false, "")
	skipRepos := fs.Bool("skip-repos", false, "")
	noRefresh := fs.Bool("no-refresh", false, "")
	scopeFlag := fs.String("scope", "", "")
	cwd := fs.String("cwd", ".", "")

	if err := fs.Parse(args); err != nil {
		fmt.Fprint(stderr, configureUsage)
		return 2
	}

	modeCount := 0
	if *printMode {
		modeCount++
	}
	if len(setArgs) > 0 {
		modeCount++
	}
	if len(setModelArgs) > 0 {
		modeCount++
	}
	if *initRepo != "" {
		modeCount++
	}
	if modeCount > 1 {
		fmt.Fprint(stderr, configureUsage)
		return 2
	}
	scope, err := configure.ParseScope(*scopeFlag)
	if err != nil {
		fmt.Fprintf(stderr, "nerv configure: %v\n", err)
		return 2
	}
	if *scopeFlag != "" && len(setArgs) == 0 && !*printMode {
		fmt.Fprintln(stderr, "nerv configure: --scope applies to --set only: models are saved globally")
		return 2
	}

	home, err := configure.ResolveHome(opts.Home)
	if err != nil {
		fmt.Fprintf(stdout, "nerv: %v\n", err)
		return 2
	}
	paths := configure.ResolvePaths(home, *configOverride)
	if *configOverride == "" {
		workflowconfig.PrintHints(stderr, home, "")
		if refusedPreviousUser(stderr, "configure", home) {
			return 1
		}
	}
	deps := configure.Deps{Home: home, FS: opts.PluginFS, Runner: opts.Runner, Now: opts.Now, LookPath: opts.LookPath, Getenv: opts.Getenv}
	if scope != layered.Global {
		scoped, code := repositoryScope(stdout, opts, home, *configOverride, *cwd, scope, len(setArgs) > 0)
		if code != 0 {
			return code
		}
		paths.Config, paths.Scope = scoped, scope
	}

	switch {
	case *printMode:
		result, err := configure.Print(deps, paths)
		if err != nil {
			fmt.Fprintf(stdout, "nerv: %v\n", err)
			return 2
		}
		writeJSON(stdout, result)
		return 0

	case len(setArgs) > 0:
		result, err := configure.Set(deps, paths, setArgs)
		return emitMutation(stdout, result, err, *jsonOut)

	case len(setModelArgs) > 0:
		result, err := configure.SetModel(deps, paths, setModelArgs)
		return emitMutation(stdout, result, err, *jsonOut)

	case *initRepo != "":
		req := configure.InitRepoRequest{Path: *initRepo, Base: *repoBase}
		result, err := configure.InitRepo(deps, req)
		return emitMutation(stdout, result, err, *jsonOut)

	default:
		wizOpts := wizard.Options{
			Paths:        paths,
			Cwd:          wizardCwd(opts, *answersFile, *cwd),
			SettingsPath: opts.Settings,
			Color:        colorOutput(opts),
			SkipSkills:   *skipSkills,
			SkipModels:   *skipModels,
			SkipRepos:    *skipRepos,
			NoRefresh:    *noRefresh,
		}
		return runConfigureWizard(stdout, deps, opts, wizOpts, *answersFile)
	}
}

// runConfigureWizard resolves the wizard's input source — --answers when
// given, otherwise the real stdin when it is a terminal — and runs it, or
// refuses when neither applies (a non-interactive invocation with no mode
// flag and no --answers).
func runConfigureWizard(stdout io.Writer, deps configure.Deps, opts options, wizOpts wizard.Options, answersPath string) int {
	var in io.Reader
	switch {
	case answersPath != "":
		reader, err := openAnswersFile(answersPath)
		if err != nil {
			fmt.Fprintf(stdout, "nerv: %v\n", err)
			return 2
		}
		in = reader
	case opts.IsTerminal():
		in = opts.Stdin
	default:
		fmt.Fprintln(stdout, "nerv configure: stdin is not a terminal; use --print, --set, --set-model, --init-repo, or --answers <file>.")
		return 1
	}

	_, err := wizard.Run(deps, in, stdout, wizOpts)
	if err != nil {
		fmt.Fprintf(stdout, "nerv: %v\n", err)
		if errors.Is(err, wizard.ErrInputClosed) {
			return 1
		}
		return exitCodeFor(err)
	}
	return 0
}

// openAnswersFile reads path's whole content up front (small text files, one
// answer per line). A missing file is treated as an empty answers file —
// never an error.
func openAnswersFile(path string) (io.Reader, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return strings.NewReader(""), nil
		}
		return nil, err
	}
	return bytes.NewReader(data), nil
}

func writeJSON(w io.Writer, v any) {
	encoded, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintf(w, "nerv: %v\n", err)
		return
	}
	fmt.Fprintf(w, "%s\n", encoded)
}

// emitMutation formats one of Set/SetModel/InitRepo's
// results (or its refusal/environment error) and returns the process exit
// code: 0 on success, 1 on a *configure.RefusalError, 2 on any other error.
// Every branch writes to stdout, success, refusal, or unexpected error
// alike, so scripting callers can consistently parse this command's
// output from one stream.
func emitMutation(stdout io.Writer, result configure.Result, err error, jsonOut bool) int {
	if err != nil {
		fmt.Fprintln(stdout, err.Error())
		return exitCodeFor(err)
	}

	if jsonOut {
		writeJSON(stdout, result)
		return 0
	}

	if !result.Changed {
		fmt.Fprintln(stdout, "No changes.")
	} else {
		fmt.Fprintln(stdout, "Changed:")
		for _, c := range result.Changes {
			fmt.Fprintf(stdout, "  %s: %s -> %s\n", c.Key, c.From, c.To)
		}
		fmt.Fprintln(stdout, "Written:")
		for _, w := range result.Written {
			fmt.Fprintf(stdout, "  %s\n", w)
		}
	}
	for _, w := range result.Warnings {
		fmt.Fprintf(stdout, "Warning: %s\n", w)
	}
	return 0
}

// repositoryScope is the repository or local config.yaml for cwd, after
// checking the repository is initialized for NERV; when writing, a local
// file is first kept out of git. code is the exit code to return when it
// is not 0.
func repositoryScope(stdout io.Writer, opts options, home, configOverride, cwd string, scope layered.Layer, writing bool) (path string, code int) {
	ctx := context.Background()
	p, err := configure.LayeredPaths(ctx, opts.Runner, home, configOverride, cwd)
	if err != nil {
		fmt.Fprintf(stdout, "nerv: %v\n", err)
		return "", 2
	}
	dir := p.Root
	if dir == "" {
		dir, _ = filepath.Abs(cwd)
	}
	initialized := false
	if p.Root != "" {
		if err := paths.RefusePreviousProject(p.Root); err != nil {
			fmt.Fprintln(stdout, err.Error())
			return "", 1
		}
		if initialized, err = configure.Initialized(p.Root); err != nil {
			fmt.Fprintf(stdout, "nerv: %v\n", err)
			return "", 2
		}
	}
	if !initialized {
		fmt.Fprintf(stdout, "%s is not initialized for NERV: run nerv configure --init-repo %s\n", dir, dir)
		return "", 1
	}
	if scope == layered.Repo {
		return p.Repo, 0
	}
	if !writing {
		return p.Local, 0
	}
	if _, err := layered.EnsureIgnored(ctx, opts.Runner, p.Root); err != nil {
		fmt.Fprintf(stdout, "nerv: %v\n", err)
		return "", 2
	}
	return p.Local, 0
}

// wizardCwd is where the wizard looks for an initialized repository to
// offer the save scope: only in an interactive run. A scripted run
// (--answers, or no terminal) asks nothing new, so existing answer files
// keep their meaning, and saves globally.
func wizardCwd(opts options, answersFile, cwd string) string {
	if answersFile != "" || !opts.IsTerminal() {
		return ""
	}
	return cwd
}
