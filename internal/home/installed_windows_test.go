package home

import (
	"path/filepath"
	"strings"
	"testing"
)

// The PowerShell phpv made current from PHPV_HOME as the user typed it,
// and Windows paths ignore case: a junction whose target spells the root
// in another case still points at the active version.
func TestHome_ActiveWithTheRootSpelledInAnotherCase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		spell func(string) string
	}{
		{name: "upper_case", spell: strings.ToUpper},
		{name: "lower_case", spell: strings.ToLower},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(filepath.Join(t.TempDir(), "phpv"), Options{})
			makeFolders(t, h.Root(), filepath.Join("versions", "8.5"))

			pointCurrent(t, h, filepath.Join(tc.spell(h.Root()), "versions", "8.5"))

			assertActive(t, h, "8.5")
		})
	}
}
