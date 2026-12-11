package doctor

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestProgramsBefore_FindsWhereTheProgramOfPhpvStandsInTheList(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	want := filepath.Join(dir, "phpv", "current", "php")
	other := filepath.Join(dir, "other", "php")
	third := filepath.Join(dir, "third", "php")

	tests := []struct {
		name       string
		found      []string
		wantBefore []string
		wantFound  bool
	}{
		{name: "first", found: []string{want, other}, wantBefore: nil, wantFound: true},
		{name: "after_one", found: []string{other, want}, wantBefore: []string{other}, wantFound: true},
		{name: "after_two_in_order", found: []string{other, third, want}, wantBefore: []string{other, third}, wantFound: true},
		{name: "absent", found: []string{other, third}, wantBefore: nil, wantFound: false},
		{name: "nothing_found", found: nil, wantBefore: nil, wantFound: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			before, found := programsBefore(tc.found, want)
			if diff := cmp.Diff(tc.wantBefore, before); diff != "" || found != tc.wantFound {
				t.Errorf("programsBefore(%q, %q) = %q, %v, want %q, %v; (-want +got):\n%s",
					tc.found, want, before, found, tc.wantBefore, tc.wantFound, diff)
			}
		})
	}
}
