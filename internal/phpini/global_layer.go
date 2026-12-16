package phpini

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// firstGlobalLayer is the global layer that a first installation starts
// with, as the spec's First global layer gives it: a common set of
// extensions and no memory limit, visible and editable.
const firstGlobalLayer = `[extensions]
curl = true
fileinfo = true
intl = true
mbstring = true
openssl = true
sodium = true
zip = true

[settings]
memory_limit = "-1"
`

// EnsureGlobalLayer writes the first global layer to config\global.toml
// when that file is missing, and reports whether it did. An existing file
// stays as it is, even an empty one. When to call it is the caller's
// decision, and the caller holds the lock.
func (s *Service) EnsureGlobalLayer() (bool, error) {
	path := s.home.GlobalLayerPath()

	_, err := os.Lstat(path)
	if err == nil {
		return false, nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("look for the global layer %s: %w", path, err)
	}

	if err := writeLayerText(s.home, path, []byte(firstGlobalLayer)); err != nil {
		return false, err
	}

	return true, nil
}
