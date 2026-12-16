package versions

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// isDLL reports whether name is the one of a DLL.
func isDLL(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".dll")
}

// copyMissingFiles copies from the folder from to the folder to each file
// whose name keep accepts and that to lacks, so a new patch has what the
// folder of the old one gained, like a php_xdebug.dll added by hand. A
// missing from has nothing to keep.
func copyMissingFiles(from, to string, keep func(name string) bool) error {
	entries, err := os.ReadDir(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("list the files of %s: %w", from, err)
	}

	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !keep(name) {
			continue
		}

		if err := copyMissing(filepath.Join(from, name), filepath.Join(to, name)); err != nil {
			return fmt.Errorf("keep %s: %w", name, err)
		}
	}

	return nil
}

// copyMissing copies the file at from to to, unless a file is at to
// already, whatever the case of its name on Windows.
func copyMissing(from, to string) error {
	content, err := os.ReadFile(from)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}

	file, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}

	if err != nil {
		return err
	}

	_, err = file.Write(content)

	return errors.Join(err, file.Close())
}
