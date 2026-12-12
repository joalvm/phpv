package selfupdate

import (
	"os"
	"path/filepath"
	"testing"
)

// makeDirs creates each folder of dirs below root.
func makeDirs(t *testing.T, root string, dirs ...string) {
	t.Helper()

	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
}

func TestInstalledByScoop(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// dirs are the folders of the machine, below one temporary root.
		dirs []string
		// exe is the path of phpv below that root.
		exe  string
		want bool
	}{
		{
			name: "the_default_root_through_the_current_junction",
			dirs: []string{"Users/me/scoop/shims", "Users/me/scoop/apps/phpv/current"},
			exe:  "Users/me/scoop/apps/phpv/current/phpv.exe", want: true,
		},
		{
			name: "a_version_folder",
			dirs: []string{"Users/me/scoop/shims", "Users/me/scoop/apps/phpv/v0.1.0"},
			exe:  "Users/me/scoop/apps/phpv/v0.1.0/phpv.exe", want: true,
		},
		{
			name: "a_custom_root",
			dirs: []string{"tools/package manager/shims", "tools/package manager/apps/phpv/current"},
			exe:  "tools/package manager/apps/phpv/current/phpv.exe", want: true,
		},
		{
			name: "the_global_root",
			dirs: []string{"ProgramData/scoop/shims", "ProgramData/scoop/apps/phpv/current"},
			exe:  "ProgramData/scoop/apps/phpv/current/phpv.exe", want: true,
		},
		{
			name: "folders_in_any_case",
			dirs: []string{"Scoop/SHIMS", "Scoop/Apps/PHPV/current"},
			exe:  "Scoop/Apps/PHPV/current/phpv.exe", want: true,
		},
		{
			name: "right_beside_the_apps_folder_of_phpv",
			dirs: []string{"scoop/shims", "scoop/apps/phpv"},
			exe:  "scoop/apps/phpv/phpv.exe", want: true,
		},
		{
			name: "apps_phpv_without_shims_beside_its_parent",
			dirs: []string{"scoop/apps/phpv/current"},
			exe:  "scoop/apps/phpv/current/phpv.exe",
		},
		{
			name: "shims_in_another_place",
			dirs: []string{"scoop/apps/phpv/current", "scoop/apps/shims", "scoop/apps/phpv/shims"},
			exe:  "scoop/apps/phpv/current/phpv.exe",
		},
		{
			name: "another_app_of_scoop",
			dirs: []string{"scoop/shims", "scoop/apps/composer/current"},
			exe:  "scoop/apps/composer/current/phpv.exe",
		},
		{
			name: "a_phpv_folder_that_is_not_in_apps",
			dirs: []string{"scoop/shims", "scoop/tools/phpv/current"},
			exe:  "scoop/tools/phpv/current/phpv.exe",
		},
		{
			name: "the_apps_folder_itself",
			dirs: []string{"scoop/shims", "scoop/apps"},
			exe:  "scoop/apps/phpv.exe",
		},
		{
			name: "the_script_install",
			dirs: []string{"Users/me/AppData/Local/phpv/bin"},
			exe:  "Users/me/AppData/Local/phpv/bin/phpv.exe",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			makeDirs(t, root, tc.dirs...)

			if got := installedByScoop(filepath.Join(root, filepath.FromSlash(tc.exe))); got != tc.want {
				t.Errorf("installedByScoop(%q) = %t, want %t", tc.exe, got, tc.want)
			}
		})
	}
}

func TestInstalledByScoop_AFileNamedShimsIsNoShimsFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	makeDirs(t, root, "scoop/apps/phpv/current")

	if err := os.WriteFile(filepath.Join(root, "scoop", "shims"), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}

	if installedByScoop(filepath.Join(root, "scoop", "apps", "phpv", "current", "phpv.exe")) {
		t.Error("installedByScoop with a file named shims beside apps = true, want false")
	}
}

func TestInstalledByScoop_AnUnknownPathIsNoScoopInstall(t *testing.T) {
	t.Parallel()

	for _, exe := range []string{"", "phpv.exe", string(filepath.Separator)} {
		if installedByScoop(exe) {
			t.Errorf("installedByScoop(%q) = true, want false", exe)
		}
	}
}
