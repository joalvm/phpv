package versions

import (
	"testing"

	"github.com/joalvm/phpv/internal/home"
)

func TestActive_ReturnsTheActiveVersionAndItsPatch(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.5")

	got, found, err := New(h, Options{ProductVersion: readPatch}).Active()
	if want := (ActiveVersion{Minor: "8.5", Patch: "8.5.13"}); err != nil || !found || got != want {
		t.Errorf("Active() = %+v, %v, %v, want %+v, true, nil", got, found, err, want)
	}
}

func TestActive_KeepsTheMinorWhenNoPatchCanBeRead(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": ""})
	activate(t, h, "8.5")

	got, found, err := New(h, Options{ProductVersion: readPatch}).Active()
	if want := (ActiveVersion{Minor: "8.5"}); err != nil || !found || got != want {
		t.Errorf("Active() = %+v, %v, %v, want %+v, true, nil", got, found, err, want)
	}
}

func TestActive_NoActiveVersionIsNoError(t *testing.T) {
	t.Parallel()

	cases := append(brokenCurrents(), brokenCurrent{name: "no_current", apply: func(*testing.T, home.Home) {}})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.3": "8.3.28", "8.5": "8.5.13"})
			tc.apply(t, h)

			got, found, err := New(h, Options{ProductVersion: readPatch}).Active()
			if err != nil || found || got != (ActiveVersion{}) {
				t.Errorf("Active() = %+v, %v, %v, want no version and no error", got, found, err)
			}
		})
	}
}
