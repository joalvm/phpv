package home

import (
	"path/filepath"
	"testing"
)

// Git Bash users often write a Windows path with forward slashes, like
// C:/phpv. Every path phpv derives from the root, like the target of
// current, must still read as Windows writes it.
func TestResolve_TurnsForwardSlashesIntoBackslashes(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	home := filepath.Join(base, "phpv ñandú")
	local := filepath.Join(base, "AppData", "Local")

	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{name: "phpv_home", env: map[string]string{"PHPV_HOME": filepath.ToSlash(home)}, want: home},
		{name: "localappdata", env: map[string]string{"LOCALAPPDATA": filepath.ToSlash(local)}, want: filepath.Join(local, "phpv")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := Resolve(fakeEnv(tc.env))
			if err != nil || got != tc.want {
				t.Errorf("Resolve(%v) = %q, %v, want %q", tc.env, got, err, tc.want)
			}
		})
	}
}
