package project

import (
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// holdFile keeps the file of path open until the test ends, so nothing can
// replace it.
func holdFile(t *testing.T, path string) {
	t.Helper()

	platformtest.HoldOpen(t, path)
}
