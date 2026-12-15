package selfupdate

import (
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// refuseNewFiles makes the folder at dir refuse a new file, as a folder
// that needs administrator rights does, with an access list that the test
// changes without them.
func refuseNewFiles(t *testing.T, dir string) {
	t.Helper()

	platformtest.DenyNewFiles(t, dir)
}
