package setup

import (
	"path/filepath"
	"strings"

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

// isBelow reports whether path lies inside the folder root, compared as
// the system compares paths.
func isBelow(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}

	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
