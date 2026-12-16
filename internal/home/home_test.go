package home

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/platform"
)

// testBusyWait is how long a test gives a file that another handle holds:
// milliseconds, where production waits 2 seconds.
const testBusyWait = 50 * time.Millisecond

func TestResolve_ChoosesTheRoot(t *testing.T) {
	t.Parallel()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd error = %v", err)
	}

	base := t.TempDir()
	home := filepath.Join(base, "phpv")
	spaced := filepath.Join(base, "Program Files", "phpv ñandú")
	local := filepath.Join(base, "AppData", "Local")

	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{name: "phpv_home_absolute", env: map[string]string{"PHPV_HOME": home}, want: home},
		{name: "phpv_home_with_spaces_and_non_ascii_letters", env: map[string]string{"PHPV_HOME": spaced}, want: spaced},
		{name: "phpv_home_relative", env: map[string]string{"PHPV_HOME": "phpv-home"}, want: filepath.Join(wd, "phpv-home")},
		{
			name: "phpv_home_relative_to_the_parent",
			env:  map[string]string{"PHPV_HOME": filepath.Join("..", "phpv ñandú")},
			want: filepath.Join(filepath.Dir(wd), "phpv ñandú"),
		},
		{
			name: "phpv_home_with_a_trailing_separator",
			env:  map[string]string{"PHPV_HOME": home + string(filepath.Separator)},
			want: home,
		},
		{name: "phpv_home_over_localappdata", env: map[string]string{"PHPV_HOME": home, "LOCALAPPDATA": local}, want: home},
		{name: "localappdata_only", env: map[string]string{"LOCALAPPDATA": local}, want: filepath.Join(local, "phpv")},
		{
			name: "empty_phpv_home_and_localappdata",
			env:  map[string]string{"PHPV_HOME": "", "LOCALAPPDATA": local},
			want: filepath.Join(local, "phpv"),
		},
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

func TestResolve_NeitherVariableIsAnError(t *testing.T) {
	t.Parallel()

	env := map[string]string{"PHPV_HOME": "", "LOCALAPPDATA": ""}

	got, err := Resolve(fakeEnv(env))
	if !errors.Is(err, ErrNoRoot) || got != "" {
		t.Fatalf("Resolve(%v) = %q, %v, want \"\" and ErrNoRoot", env, got, err)
	}

	for _, name := range []string{"PHPV_HOME", "LOCALAPPDATA"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("Resolve(%v) error = %q, want it to name %s", env, err, name)
		}
	}
}

func TestNew_KeepsTheRootAndTheLockWait(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "phpv ñandú")

	tests := []struct {
		name string
		opts Options
		want time.Duration
	}{
		{name: "zero_means_ten_seconds", opts: Options{}, want: 10 * time.Second},
		{name: "given_wait", opts: Options{LockWait: 5 * time.Millisecond}, want: 5 * time.Millisecond},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(root, tc.opts)

			if got := h.Root(); got != root {
				t.Errorf("New(%q, %+v).Root() = %q, want %q", root, tc.opts, got, root)
			}

			if h.lockWait != tc.want {
				t.Errorf("New(%q, %+v) lock wait = %v, want %v", root, tc.opts, h.lockWait, tc.want)
			}
		})
	}
}

// fakeEnv returns a getenv that reads env, so no test reads or changes the
// environment of the process.
func fakeEnv(env map[string]string) func(string) string {
	return func(name string) string { return env[name] }
}

func TestNew_BusyWaitIsTheProductionWaitUnlessTheOptionsSetIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		set  time.Duration
		want time.Duration
	}{
		{name: "zero", set: 0, want: platform.BusyWait},
		{name: "a_test_wait", set: 40 * time.Millisecond, want: 40 * time.Millisecond},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := New(t.TempDir(), Options{BusyWait: tc.set}).busyWait; got != tc.want {
				t.Errorf("New(Options{BusyWait: %v}) waits %v for a busy file, want %v", tc.set, got, tc.want)
			}
		})
	}
}
