package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

func TestSync_LeavesTheHeaderAndWhatTheProjectLacksWhenItsWindowCloses(t *testing.T) {
	t.Parallel()

	m, dir := tienda(t, "gd", "intl")

	var asked WindowRequest

	m.window = func(_ context.Context, req WindowRequest) error {
		asked = req

		return nil
	}

	got := m.run(t, spanish(), dir, "sync", "--force")

	consoletest.Screen(t, "sync-closed", got.shown())

	if got.code != 0 || asked.Dir != dir || !asked.Force || asked.Report.PHP.Minor != "8.5" {
		t.Errorf("exit code = %d and the window got %q, force %t, PHP %q", got.code, asked.Dir, asked.Force, asked.Report.PHP.Minor)
	}
}

func TestSync_EndsAsItsWindowSays(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		left func(t *testing.T, m machine) error
		code int
		want string
	}{
		{"everything_there", func(*testing.T, machine) error { return nil }, 0, "The project has everything it asks for."},
		{"a_change_failed", func(*testing.T, machine) error { return errors.New("the disk is full") }, 1, "Something went wrong"},
		{"an_incomplete_change", func(*testing.T, machine) error { return console.ErrIncomplete }, 1, "The project has everything it asks for."},
		{"no_active_php", func(t *testing.T, m machine) error {
			t.Helper()

			if err := os.Remove(m.home.CurrentPath()); err != nil {
				t.Fatalf("leave no active PHP: %v", err)
			}

			return nil
		}, 1, "No PHP version is active"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
			composerSees(t, m, loadedInPlatform()...)
			m.window = func(context.Context, WindowRequest) error { return tt.left(t, m) }

			got := m.run(t, english(), projectIn(t, "app", composerWith("acme/shop", "^8.3"), ""), "sync")

			if got.code != tt.code || !strings.Contains(got.shown(), tt.want) {
				t.Errorf("exit code = %d, want %d and %q:\n%s", got.code, tt.code, tt.want, got.shown())
			}
		})
	}
}

func TestSync_ItsWindowNeverOpensForCheckOrWithAProjectThatCannotBeRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		manifest string
		args     []string
		code     int
	}{
		{"check", composerWith("acme/shop", "^8.3"), []string{"sync", "--check"}, 0},
		{"unreadable_project", "{", []string{"sync"}, 1},
		{"folder_without_project", "", []string{"sync"}, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
			composerSees(t, m, loadedInPlatform()...)
			m.window = func(context.Context, WindowRequest) error {
				t.Error("the window opened")

				return nil
			}

			got := m.run(t, english(), projectIn(t, "app", tt.manifest, ""), tt.args...)

			if got.code != tt.code {
				t.Errorf("exit code = %d, want %d:\n%s", got.code, tt.code, got.shown())
			}
		})
	}
}

func TestSync_SettingsThatCannotBeReadShowBeforeItsWindow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		layer    string
		requires []string
	}{
		{"global_with_no_extension_asked", "", nil},
		{"global_with_extensions_asked", "", []string{"gd"}},
		{"active_version_with_no_extension_asked", "8.5", nil},
		{"active_version_with_extensions_asked", "8.5", []string{"gd"}},
		// The window shows the settings of every version.
		{"another_version", "8.4", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", map[string]build{"8.4": {patch: "8.4.28"}, "8.5": {patch: "8.5.13"}})
			composerSees(t, m, loadedInPlatform()...)
			m.window = func(context.Context, WindowRequest) error {
				t.Error("the window opened")

				return nil
			}

			path := m.home.GlobalLayerPath()
			if tt.layer != "" {
				var err error
				if path, err = m.home.LayerPath(tt.layer); err != nil {
					t.Fatal(err)
				}
			}

			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}

			writeFile(t, path, "[extensions")

			dir := projectIn(t, "app", composerWith("acme/shop", "^8.3", tt.requires...), "")

			got := m.run(t, english(), dir, "sync")

			if got.code != 1 || !strings.Contains(got.shown(), filepath.Base(path)) {
				t.Errorf("exit code = %d, want 1 and the file %s:\n%s", got.code, filepath.Base(path), got.shown())
			}
		})
	}
}

func TestSync_AnActivePHPThatDoesNotRunShowsBeforeItsWindow(t *testing.T) {
	t.Parallel()

	for name, requires := range map[string][]string{"no_extension_asked": nil, "extensions_asked": {"gd"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
			composerSees(t, m, loadedInPlatform()...)
			m.window = func(context.Context, WindowRequest) error {
				t.Error("the window opened")

				return nil
			}

			folder, err := m.home.VersionPath("8.5")
			if err != nil {
				t.Fatal(err)
			}

			phpexectest.Refuse(t, folder, 3, "PHP Startup failed")

			got := m.run(t, english(), projectIn(t, "app", composerWith("acme/shop", "^8.3", requires...), ""), "sync")

			if got.code != 1 || !strings.Contains(got.shown(), "PHP 8.5 did not run") {
				t.Errorf("exit code = %d, want 1 and that PHP 8.5 does not run:\n%s", got.code, got.shown())
			}
		})
	}
}
