package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
)

// Migration is what phpv setup did to migrate a PowerShell phpv
// installation, as the migration field of its --json document holds it.
// The three lists are empty, never nil, so each prints as [].
type Migration struct {
	// Versions holds one item of the ini import document for each version
	// whose php.ini moved into layers.
	Versions []phpini.ImportedVersion `json:"versions"`

	// Global are the names that went to the global layer.
	Global []phpini.ChangedName `json:"global"`

	// Deleted are the old Composer launchers that the run deleted.
	Deleted []string `json:"deleted"`

	// OldScript is the folder of the old script, which phpv never touches and
	// the user can delete, or nil when no entry of the user PATH named it, or
	// when the folder is the phpv folder or holds it.
	OldScript *string `json:"old_script"`

	// OldFiles are phpv.ps1 and phpv.cmd, with their paths, when the old
	// script lives in the phpv folder or in a folder that holds it, so the
	// user can delete those two files and no folder. The document lists
	// them beside an old_script that says null, as for any folder phpv
	// cannot name. A migration of any other layout has none, and its
	// document holds an empty list, as it does for each other list.
	OldFiles []string `json:"old_files"`
}

// migrate migrates a PowerShell phpv installation, when recognize finds one
// in the machine, as the spec's Migration says. Its steps are those of the
// spec, in order and each for what it finds: the layers, then the user
// PATH, then the old launchers. A step that fails stops the ones after it,
// so a migration that fails in the layers leaves the PATH and the launchers
// as they were.
func (s *Service) migrate(ctx context.Context, env platform.UserEnv, result *Result) error {
	entries, err := env.PathEntries()
	if err != nil {
		return &userEnvError{value: "PATH", err: err}
	}

	found, err := s.recognize(entries)
	if err != nil || !found.found() {
		return err
	}

	migrated, err := phpini.New(s.home).WithPHPWait(s.opts.PHPWait).Migrate(ctx)
	if edited, ok := errors.AsType[*phpini.EditedError](err); ok {
		return &editedError{edited: edited}
	}

	// A php.ini that could not be replaced leaves the layers moved, so the
	// result says what each version got.
	if _, renamed := errors.AsType[*phpini.RenameError](err); err != nil && !renamed {
		return err
	}

	result.Migration = &Migration{Versions: migrated.Versions, Global: migrated.Global, Deleted: []string{}, OldFiles: []string{}}
	result.Migration.OldFiles = append(result.Migration.OldFiles, found.files...)

	if found.script != "" {
		result.Migration.OldScript = &found.script
	}

	if err != nil {
		return err
	}

	if err := s.leavePath(env, entries, found, result); err != nil {
		return err
	}

	return deleteLaunchers(found.launchers, result.Migration)
}

// leavePath takes the folder of the old command and the composer folder out
// of the user PATH, and records in result which entries left. entries are
// those of the PATH before.
func (s *Service) leavePath(env platform.UserEnv, entries []string, found artifacts, result *Result) error {
	leaving := slices.Concat(found.commandEntries, found.composerEntries)
	if len(leaving) == 0 {
		return nil
	}

	written, err := env.RemoveFromPath(leaving...)
	if err != nil {
		return &userEnvError{value: "PATH", err: err}
	}

	if !written {
		return nil
	}

	after, err := env.PathEntries()
	if err != nil {
		return &userEnvError{value: "PATH", err: err}
	}

	result.Path.Removed = onlyIn(entries, after)

	return nil
}

// deleteLaunchers deletes the old launchers of Composer, and lists in
// migration the ones it deleted. A launcher that is gone already is none.
func deleteLaunchers(launchers []string, migration *Migration) error {
	for _, path := range launchers {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return fmt.Errorf("delete the old Composer launcher: %w", err)
		}

		migration.Deleted = append(migration.Deleted, path)
	}

	return nil
}
