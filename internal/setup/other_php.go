package setup

import (
	"os"
	"path/filepath"

	"github.com/joalvm/phpv/internal/platform"
)

// otherPHP returns the path of every php program, like php.exe or php.bat,
// that the PATH of the running process finds outside the phpv folder, in
// the order of the PATH. Windows puts the system PATH before the user PATH,
// so such a program can win over the PHP of phpv. The list is empty, never
// nil, when the PATH finds none.
func (s *Service) otherPHP() []string {
	others := []string{}

	for _, path := range platform.FindPrograms("php", s.opts.Getenv) {
		if !isBelow(s.home.Root(), path) {
			others = append(others, path)
		}
	}

	return others
}

// isBelow reports whether path lies inside the folder root: one of the
// folders above path is root itself, as the system tells by the file, so
// any spelling of the folders, like their 8.3 names or their case, finds
// it. A root or a folder that Windows cannot read is no folder above path.
func isBelow(root, path string) bool {
	rootInfo, err := os.Stat(root)
	if err != nil {
		return false
	}

	for dir := filepath.Dir(path); ; {
		if info, err := os.Stat(dir); err == nil && os.SameFile(rootInfo, info) {
			return true
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}

		dir = parent
	}
}
