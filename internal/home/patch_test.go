package home

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpbuild"
)

func TestHome_PatchReadsTheProductVersionOfAnInstalledVersion(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	writeVersion(t, h, "8.5", "8.5.13")
	writeVersion(t, h, "8.4", "")
	writeVersion(t, h, "8.3", "not a version")

	tests := []struct {
		minor string
		want  phpbuild.Version
		known bool
	}{
		{minor: "8.5", want: phpbuild.Version{Major: 8, Minor: 5, Patch: 13}, known: true},
		{minor: "8.4"},
		{minor: "8.3"},
		{minor: "8.2"},
		{minor: "../8.5"},
	}

	for _, tc := range tests {
		got, known := h.Patch(tc.minor)
		if known != tc.known || cmp.Diff(tc.want, got) != "" {
			t.Errorf("Patch(%q) = %+v, %v, want %+v, %v", tc.minor, got, known, tc.want, tc.known)
		}
	}
}
