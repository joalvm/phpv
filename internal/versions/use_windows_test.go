package versions

import (
	"strings"
	"testing"
)

func TestCheckPath_ReadsCurrentWithoutCase(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	activate(t, h, "8.5")

	warning, otherPHP := New(h, Options{SearchPath: strings.ToUpper(h.CurrentPath())}).checkPath()
	if warning != pathOK || otherPHP != "" {
		t.Errorf("checkPath() with current in capitals = %q, %q, want no warning", warning, otherPHP)
	}
}
