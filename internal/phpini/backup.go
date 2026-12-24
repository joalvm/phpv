package phpini

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joalvm/phpv/internal/home"
)

// backupName is the file beside a php.ini that keeps the php.ini that an
// import replaced. The ones after the first end in their number, like
// php.ini.phpv-bak.2.
const backupName = "php.ini.phpv-bak"

// IsBackup reports whether name is the one of a file that keeps a php.ini
// that an import replaced.
func IsBackup(name string) bool {
	return strings.HasPrefix(name, backupName)
}

// keptIni is a php.ini that a file beside it keeps.
type keptIni struct {
	// path is that file.
	path string
	// created is false when the file was there already, with the same text.
	created bool
}

// keepIni keeps text, the php.ini of b, in a file beside it. A backup may be
// the only copy of what an import left out, so keepIni never writes over
// one: it takes the first name that is free, or the backup that holds text
// already.
func keepIni(h home.Home, b build, text []byte) (keptIni, error) {
	for n := 1; ; n++ {
		path := backupPath(b, n)

		kept, err := os.ReadFile(path)

		switch {
		case errors.Is(err, fs.ErrNotExist):
			return keptIni{path: path, created: true}, h.WriteFile(path, text)
		case err != nil:
			return keptIni{}, fmt.Errorf("read the backup %s: %w", path, err)
		case bytes.Equal(kept, text):
			return keptIni{path: path}, nil
		}
	}
}

// KeepIni keeps the php.ini of the folder from in a file of the folder to,
// for a build that takes its place, when that php.ini holds what phpv cannot
// write again: it was edited by hand, phpv did not generate it, or it is
// read-only. It returns the name of that file, chosen as keepIni does, or ""
// when there was nothing to keep.
func (s *Service) KeepIni(from, to string) (string, error) {
	old := build{minor: filepath.Base(from), dir: from}

	text, found, err := old.currentIni()
	if err != nil || !found {
		return "", err
	}

	if !Edited(text) && !home.IsReadOnly(old.iniPath()) {
		return "", nil
	}

	kept, err := keepIni(s.home, build{dir: to}, text)
	if err != nil {
		return "", err
	}

	return filepath.Base(kept.path), nil
}

// backupPath returns the file of backup number n, from 1, of the php.ini
// of b.
func backupPath(b build, n int) string {
	path := filepath.Join(b.dir, backupName)
	if n > 1 {
		path += "." + strconv.Itoa(n)
	}

	return path
}
