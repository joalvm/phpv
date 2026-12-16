package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
)

// artifacts are the traces of a PowerShell phpv installation that
// recognize found.
type artifacts struct {
	// phpIni is true when the php.ini of an installed version holds the block
	// that the PowerShell phpv appended.
	phpIni bool

	// launchers are the old Composer launchers that exist, composer.bat and
	// composer in the composer folder, in that order.
	launchers []string

	// commandEntries are the entries of the user PATH, as the registry holds
	// them, that name a folder with phpv.cmd whose parent holds phpv.ps1:
	// the folder of the old command. They leave out the bin and current
	// folders of phpv, which phpv itself keeps on the PATH.
	commandEntries []string

	// script is the folder of the old script, the parent of the first
	// folder of the old command, or "" when no entry names one. It is never
	// the phpv folder or a folder that holds it, since the user could not
	// delete it.
	script string

	// files are phpv.ps1 and phpv.cmd, with their paths, when the first
	// folder of the old command has a parent that is the phpv folder or
	// holds it, or nil: the user can delete those two files and no more.
	files []string

	// composerEntries are the entries of the user PATH that name the composer
	// folder of the phpv folder, where the old launchers lived. They leave
	// the PATH with the old command, but are no artifact by themselves:
	// phpv no longer writes them, and a user may have put one there.
	composerEntries []string
}

// found reports whether recognize found an artifact of a PowerShell phpv
// installation, as the spec's Migration lists them.
func (a artifacts) found() bool {
	return a.phpIni || len(a.launchers) > 0 || len(a.commandEntries) > 0
}

// recognize looks for the artifacts of a PowerShell phpv installation:
// entries are the raw entries of the user PATH. It never recognizes by a
// missing config folder, because phpv creates that folder on its first
// write.
func (s *Service) recognize(entries []string) (artifacts, error) {
	phpIni, err := s.hasPowerShellIni()
	if err != nil {
		return artifacts{}, err
	}

	found := artifacts{phpIni: phpIni, launchers: s.oldLaunchers()}

	for _, entry := range entries {
		folder := s.expand(entry)

		switch {
		case isFile(filepath.Join(folder, "phpv.cmd")) && isFile(filepath.Join(filepath.Dir(folder), "phpv.ps1")):
			s.noteCommand(&found, entry, folder)
		case sameFolder(folder, s.home.ComposerDir()):
			found.composerEntries = append(found.composerEntries, entry)
		}
	}

	return found, nil
}

// noteCommand records in found an entry of the user PATH whose folder holds
// the old command. The entry leaves the PATH, unless the folder is the bin
// or the current folder of phpv: the PowerShell phpv could live in the phpv
// folder, and phpv needs its own folders on the PATH. The parent of the
// folder is the old script: it is script when the user can delete it, and
// files, the two files, when it is the phpv folder or holds it. Each keeps
// the first one found.
func (s *Service) noteCommand(found *artifacts, entry, folder string) {
	if !sameFolder(folder, s.home.BinDir()) && !sameFolder(folder, s.home.CurrentPath()) {
		found.commandEntries = append(found.commandEntries, entry)
	}

	script := filepath.Dir(folder)

	switch {
	case !holds(script, s.home.Root()) && found.script == "":
		found.script = script
	case holds(script, s.home.Root()) && found.files == nil:
		found.files = []string{filepath.Join(script, "phpv.ps1"), filepath.Join(folder, "phpv.cmd")}
	}
}

// hasPowerShellIni reports whether the php.ini of an installed version is
// one that the PowerShell phpv left. A version without a php.ini has none.
func (s *Service) hasPowerShellIni() (bool, error) {
	minors, err := s.home.Installed()
	if err != nil {
		return false, err
	}

	for _, minor := range minors {
		dir, err := s.home.VersionPath(minor)
		if err != nil {
			return false, err
		}

		text, err := os.ReadFile(filepath.Join(dir, "php.ini"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return false, fmt.Errorf("read the php.ini of %s: %w", minor, err)
		}

		if phpini.PowerShellBlock(text) {
			return true, nil
		}
	}

	return false, nil
}

// oldLaunchers returns the launchers of Composer that the PowerShell phpv
// wrote and that exist: composer.bat, then composer, in the composer
// folder.
func (s *Service) oldLaunchers() []string {
	var found []string

	for _, name := range []string{"composer.bat", "composer"} {
		if path := filepath.Join(s.home.ComposerDir(), name); isFile(path) {
			found = append(found, path)
		}
	}

	return found
}

// expand returns the folder that a PATH entry names: without the quotes and
// the final separator that Windows lets an entry have, and with its variables
// expanded with the environment of the running process. PHPV_HOME is the phpv
// folder even when the process does not have it, as in a terminal that was
// open before the old setup saved it.
func (s *Service) expand(entry string) string {
	return filepath.Clean(platform.ExpandFolder(strings.ReplaceAll(entry, `"`, ""), func(name string) string {
		if value := s.opts.Getenv(name); value != "" || !strings.EqualFold(name, homeVariable) {
			return value
		}

		return s.home.Root()
	}))
}

// sameFolder reports whether two paths name the same folder: spelled alike
// but for the case, or one folder on disk under two spellings.
func sameFolder(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) || platform.SameFile(a, b)
}

// holds reports whether path is folder or lies inside it: path or one of the
// folders above it is folder itself, as the system tells by the file, so any
// spelling of the folders, like their 8.3 names or their case, finds it. A
// folder that the system cannot read holds nothing.
func holds(folder, path string) bool {
	for {
		if platform.SameFile(folder, path) {
			return true
		}

		parent := filepath.Dir(path)
		if parent == path {
			return false
		}

		path = parent
	}
}

// isFile reports whether path is a file, and no folder.
func isFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && !info.IsDir()
}
