package phpini

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/joalvm/phpv/internal/console"
)

// editedCopy is the copy of a php.ini edited by hand that a change is about to
// replace.
type editedCopy struct {
	// path is the file, and name the same as a path from the phpv folder.
	path, name string
}

// editedCopies are the copies of a change, by the minor version of each.
type editedCopies map[string]editedCopy

// keepEdited keeps, beside it, each php.ini of versions that was edited by
// hand, as keepIni does, for a change that overwrites it: the only copy of an
// edit is not lost. When one cannot be kept, it removes those that it wrote,
// so a change that stops leaves nothing behind.
func (s *Service) keepEdited(versions []build) (editedCopies, error) {
	copies := editedCopies{}

	var written []string

	for _, v := range versions {
		text, found, err := v.currentIni()
		if err != nil {
			return nil, errors.Join(err, removeFiles(written))
		}

		if !found || !Edited(text) {
			continue
		}

		kept, err := keepIni(s.home, v, text)
		if err != nil {
			return nil, errors.Join(err, removeFiles(written))
		}

		if kept.created {
			written = append(written, kept.path)
		}

		name, err := filepath.Rel(s.home.Root(), kept.path)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("name the backup of PHP %s: %w", v.minor, err), removeFiles(written))
		}

		copies[v.minor] = editedCopy{path: kept.path, name: name}
	}

	return copies, nil
}

// noted returns result with the copy of each of its versions.
func (c editedCopies) noted(result ApplyResult) ApplyResult {
	for i, version := range result.Versions {
		kept := c[version.Version]
		result.Versions[i].Backup, result.Versions[i].BackupName = kept.path, kept.name
	}

	return result
}

// BackupNames returns the backup of each php.ini edited by hand that w
// replaced, as a path from the phpv folder.
func (w Writing) BackupNames() []string {
	names := make([]string, 0, len(w.Versions))
	for _, version := range w.Versions {
		names = append(names, version.BackupName)
	}

	return names
}

// PrintBackups prints where each of names keeps a php.ini that phpv replaced,
// one line each. An empty name is a version that needed no backup, and prints
// nothing.
func PrintBackups(out *console.Console, names []string) error {
	for _, name := range names {
		if name == "" {
			continue
		}

		if err := out.Detail("phpini.import_backup", name); err != nil {
			return err
		}
	}

	return nil
}

// removeFiles removes each of paths, and joins the errors.
func removeFiles(paths []string) error {
	var errs []error

	for _, path := range paths {
		errs = append(errs, os.Remove(path))
	}

	return errors.Join(errs...)
}
