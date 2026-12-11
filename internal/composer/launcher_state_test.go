package composer

import (
	"errors"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestLauncherState_ReadsWhatTheCopyHoldsAgainstTheVersionAsked(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string

		// content is the launcher in bin, "" for none, and held the version
		// file, "" for none.
		content string
		held    string
		version string

		want LauncherState
	}{
		{
			name: "no_composer_exe", version: "v0.2.0",
			want: LauncherState{Release: true},
		},
		{
			// A version file that outlived the copy says nothing about it.
			name: "no_composer_exe_but_a_version_file", held: "v0.1.0", version: "v0.2.0",
			want: LauncherState{Release: true},
		},
		{
			name: "no_version_file", content: "launcher", version: "v0.2.0",
			want: LauncherState{Release: true, Exists: true, Stale: true},
		},
		{
			name: "the_same_version", content: "launcher", held: "v0.2.0", version: "v0.2.0",
			want: LauncherState{Release: true, Exists: true, Version: "v0.2.0"},
		},
		{
			name: "another_version", content: "launcher", held: "v0.1.0", version: "v0.2.0",
			want: LauncherState{Release: true, Exists: true, Version: "v0.1.0", Stale: true},
		},
		{
			name: "an_older_phpv_than_the_copy", content: "launcher", held: "v0.3.0", version: "v0.2.0",
			want: LauncherState{Release: true, Exists: true, Version: "v0.3.0", Stale: true},
		},
		{
			name: "a_phpv_that_is_no_release", content: "launcher", held: "v0.1.0", version: "(devel)",
			want: LauncherState{Exists: true, Version: "v0.1.0"},
		},
		{
			name: "a_pseudo_version_with_no_version_file", content: "launcher", version: "v0.1.1-0.20261211093000-3f2a9c1d4e5b",
			want: LauncherState{Exists: true},
		},
		{
			name: "a_phpv_that_is_no_release_and_no_copy", version: "(devel)",
			want: LauncherState{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)

			if tc.content != "" {
				putLauncher(t, h, tc.content, tc.held)
			} else if tc.held != "" {
				putLauncher(t, h, "launcher", tc.held)

				if err := os.Remove(h.LauncherPath()); err != nil {
					t.Fatal(err)
				}
			}

			got, err := newService(h, "").LauncherState(tc.version)
			if err != nil {
				t.Fatalf("LauncherState(%q) = %v, want no error", tc.version, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("LauncherState(%q) (-want +got):\n%s", tc.version, diff)
			}
		})
	}
}

func TestLauncherState_ChangesNothing(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "v0.1.0")

	if _, err := newService(h, "").LauncherState("v0.2.0"); err != nil {
		t.Fatal(err)
	}

	assertLauncher(t, h, "old binary", "v0.1.0")
}

func TestLauncherState_ReturnsTheErrorOfAVersionFileThatCannotBeRead(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "")

	// A folder where the version file belongs: reading it fails for another
	// reason than a missing file.
	if err := os.Mkdir(h.LauncherVersionPath(), 0o750); err != nil {
		t.Fatal(err)
	}

	got, err := newService(h, "").LauncherState("v0.2.0")
	if err == nil || errors.Is(err, os.ErrNotExist) || got != (LauncherState{}) {
		t.Fatalf("LauncherState with an unreadable version file = %+v, %v, want the zero state and an error", got, err)
	}
}
