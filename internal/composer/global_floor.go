package composer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// floorPattern matches the condition of platform_check.php on the version of
// PHP: its groups are the comparison and PHP_VERSION_ID, like 80200.
var floorPattern = regexp.MustCompile(`PHP_VERSION_ID\s*(>=|>)\s*([0-9]{1,6})\)`)

// GlobalFloor returns the lowest version of PHP that the commands of the
// global packages run with: Composer writes it in vendor/composer/
// platform_check.php, which stops them under an older PHP. It returns false
// when nothing stops them: without the file, which Composer leaves out when no
// package asks for a minimum or platform-check is off, or without the
// condition in it.
func (s *Service) GlobalFloor() (phpbuild.Version, bool, error) {
	path := filepath.Join(s.home.ComposerDir(), "vendor", "composer", "platform_check.php")

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return phpbuild.Version{}, false, nil
	}

	if err != nil {
		return phpbuild.Version{}, false, fmt.Errorf("read the PHP that the global packages ask for in %s: %w", path, err)
	}

	floor, ok := readFloor(string(data))

	return floor, ok, nil
}

// readFloor returns the lowest version of PHP that the condition in content
// takes, and false without one. PHP_VERSION_ID is 10000 times the major
// number plus 100 times the minor number plus the patch.
func readFloor(content string) (phpbuild.Version, bool) {
	match := floorPattern.FindStringSubmatch(content)
	if match == nil {
		return phpbuild.Version{}, false
	}

	id, err := strconv.Atoi(match[2])
	if err != nil {
		return phpbuild.Version{}, false
	}

	if match[1] == ">" {
		id++
	}

	return phpbuild.Version{Major: id / 10000, Minor: id / 100 % 100, Patch: id % 100}, true
}
