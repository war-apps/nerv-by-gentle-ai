package configure

import (
	"fmt"
	"os"
	"strings"

	"github.com/war-apps/nerv-kit-by-gentle-ai/layered"

	"github.com/war-apps/nerv-by-gentle-ai/internal/config"
)

// Set applies one or more "key=value" managed-key changes to the user-scope
// configuration: every entry is parsed and validated (ParseSetArg,
// ValidateManagedKey, ValidateManagedValue) before anything is written —
// the first invalid entry refuses the whole batch and touches nothing.
func Set(deps Deps, paths Paths, args []string) (Result, error) {
	store := Store{}
	doc, exists, err := store.Load(paths.Config)
	if err != nil {
		return Result{}, err
	}
	original := []byte(doc.String())

	working := doc
	if !exists && paths.scope() == layered.Global {
		working = config.Parse(missingUserConfigHeader)
	}

	type entry struct{ Key, Value string }
	entries := make([]entry, 0, len(args))
	for _, raw := range args {
		key, value, ok := config.ParseSetArg(raw)
		if !ok {
			return Result{}, &RefusalError{Err: fmt.Errorf("Invalid --set entry '%s'; expected key=value.", raw)}
		}
		if err := config.ValidateManagedKey(key); err != nil {
			return Result{}, &RefusalError{Err: err}
		}
		if err := config.ValidateManagedValue(key, value); err != nil {
			return Result{}, &RefusalError{Err: err}
		}
		entries = append(entries, entry{Key: key, Value: value})
	}

	changes := emptyChanges()
	touched := false
	for _, e := range entries {
		oldValue, _ := config.ManagedValue(working, e.Key)
		setValue := config.SetManagedValue
		if paths.scope() != layered.Global {
			setValue = config.SetManagedValueInLayer
		}
		changed, err := setValue(working, e.Key, e.Value)
		if err != nil {
			// Already validated above; unreachable in practice.
			return Result{}, &RefusalError{Err: err}
		}
		if changed {
			changes = append(changes, Change{Key: e.Key, From: oldValue, To: e.Value})
			touched = true
		}
	}

	if !exists && paths.scope() != layered.Global {
		// The editor separates an appended block from what precedes it; a
		// new repository or local file has nothing before it.
		working = config.Parse(strings.TrimLeft(working.String(), "\r\n"))
	}
	return finalizeMutation(deps, paths, store, working, original, touched, changes)
}

// finalizeMutation writes working to paths.Config through store when
// touched is true and its text actually differs from original, and
// assembles the shared Result shape. Shared by Set, SetModel and
// SetProviderSettings — the modes that mutate the user-scope config.yaml.
func finalizeMutation(deps Deps, paths Paths, store Store, working *config.Document, original []byte, touched bool, changes []Change) (Result, error) {
	result := Result{
		Changed:    false,
		Changes:    changes,
		Written:    emptyStrings(),
		Warnings:   emptyStrings(),
		ConfigPath: paths.Config,
		Backup:     nil,
		Scope:      string(paths.scope()),
	}

	if touched && working.String() != string(original) {
		written, backup, err := store.Save(paths.Config, working, original, deps.Now())
		if err != nil {
			return Result{}, err
		}
		if written {
			result.Changed = true
			result.Written = []string{paths.Config}
			if backup != "" && paths.scope() == layered.Repo {
				// The repository file is committed: git history is its
				// backup, and a .bak beside it would be committed too.
				if err := os.Remove(backup); err != nil {
					return Result{}, err
				}
				backup = ""
			}
			if backup != "" {
				b := backup
				result.Backup = &b
			}
		}
	}

	return result, nil
}
