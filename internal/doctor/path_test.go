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
		wantAt     string
	}{
		{name: "first", found: []string{want, other}, wantBefore: nil, wantAt: want},
		{name: "after_one", found: []string{other, want}, wantBefore: []string{other}, wantAt: want},
		{name: "after_two_in_order", found: []string{other, third, want}, wantBefore: []string{other, third}, wantAt: want},
		{name: "absent", found: []string{other, third}, wantBefore: nil, wantAt: ""},
		{name: "nothing_found", found: nil, wantBefore: nil, wantAt: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			before, at := programsBefore(tc.found, want)
			if diff := cmp.Diff(tc.wantBefore, before); diff != "" || at != tc.wantAt {
				t.Errorf("programsBefore(%q, %q) = %q, %q, want %q, %q; (-want +got):\n%s",
					tc.found, want, before, at, tc.wantBefore, tc.wantAt, diff)
			}
		})
	}
}
