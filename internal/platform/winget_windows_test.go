package platform

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// wingetEntry is the name of the uninstall entry that WinGet writes for
// the package joalvm.phpv of its community source.
const wingetEntry = "joalvm.phpv_Microsoft.Winget.Source_8wekyb3d8bbwe"

// packageFolder returns a folder where WinGet puts a package, with a space
// and non-ASCII letters in its path, as a user name can have.
func packageFolder(t *testing.T) string {
	t.Helper()

	return filepath.Join(t.TempDir(), "Usuario ñandú", "WinGet", "Packages", "joalvm.phpv_source")
}

// writeWinGetProgram writes a program at path, and the folders it needs.
func writeWinGetProgram(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("phpv"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWinGetPackages_OfFindsThePackageWhoseFolderHoldsTheProgram(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// program is the path of the program below the folder of the
		// package.
		program string
		// entries are the uninstall entries of the machine, by name, for
		// the folder of the package.
		entries func(folder string) map[string]map[string]string
		want    string
	}{
		{
			name: "the_folder_of_the_package", program: "phpv.exe",
			entries: func(folder string) map[string]map[string]string {
				return map[string]map[string]string{wingetEntry: {"WinGetPackageIdentifier": "joalvm.phpv", "InstallLocation": folder}}
			},
			want: "joalvm.phpv",
		},
		{
			name: "the_folder_in_capitals_and_with_a_final_backslash", program: "phpv.exe",
			entries: func(folder string) map[string]map[string]string {
				return map[string]map[string]string{wingetEntry: {"WinGetPackageIdentifier": "joalvm.phpv", "InstallLocation": strings.ToUpper(folder) + `\`}}
			},
			want: "joalvm.phpv",
		},
		{
			name: "a_program_in_a_folder_of_the_package", program: `bin\phpv.exe`,
			entries: func(folder string) map[string]map[string]string {
				return map[string]map[string]string{wingetEntry: {"WinGetPackageIdentifier": "joalvm.phpv", "InstallLocation": folder}}
			},
			want: "joalvm.phpv",
		},
		{
			name: "the_package_among_others", program: "phpv.exe",
			entries: func(folder string) map[string]map[string]string {
				return map[string]map[string]string{
					"other.tool_source": {"WinGetPackageIdentifier": "other.tool", "InstallLocation": filepath.Join(filepath.Dir(folder), "other.tool_source")},
					"Some Program":      {"DisplayName": "Some Program", "InstallLocation": filepath.Dir(folder)},
					wingetEntry:         {"WinGetPackageIdentifier": "joalvm.phpv", "InstallLocation": folder},
				}
			},
			want: "joalvm.phpv",
		},
		{
			name: "an_entry_that_winget_did_not_write", program: "phpv.exe",
			entries: func(folder string) map[string]map[string]string {
				return map[string]map[string]string{"phpv": {"DisplayName": "phpv", "InstallLocation": folder}}
			},
		},
		{
			name: "a_package_in_another_folder", program: "phpv.exe",
			entries: func(folder string) map[string]map[string]string {
				return map[string]map[string]string{"other.tool_source": {"WinGetPackageIdentifier": "other.tool", "InstallLocation": filepath.Join(filepath.Dir(folder), "other.tool_source")}}
			},
		},
		{
			name: "a_folder_whose_name_starts_like_the_one_of_the_program", program: "phpv.exe",
			entries: func(folder string) map[string]map[string]string {
				return map[string]map[string]string{wingetEntry: {"WinGetPackageIdentifier": "joalvm.phpv", "InstallLocation": folder[:len(folder)-1]}}
			},
		},
		{
			name: "a_package_without_a_folder", program: "phpv.exe",
			entries: func(string) map[string]map[string]string {
				return map[string]map[string]string{wingetEntry: {"WinGetPackageIdentifier": "joalvm.phpv"}}
			},
		},
		{
			name: "a_package_without_an_identifier", program: "phpv.exe",
			entries: func(folder string) map[string]map[string]string {
				return map[string]map[string]string{wingetEntry: {"WinGetPackageIdentifier": "", "InstallLocation": folder}}
			},
		},
		{
			name: "no_entries", program: "phpv.exe",
			entries: func(string) map[string]map[string]string { return nil },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			folder := packageFolder(t)
			exe := filepath.Join(folder, tc.program)
			writeWinGetProgram(t, exe)

			key := platformtest.NewUninstallKey(t)
			for name, values := range tc.entries(folder) {
				key.Add(name, values)
			}

			got, err := NewWinGetPackages(key.Subkey).Of(exe)
			if got != tc.want || err != nil {
				t.Errorf("Of(%q) = %q, %v, want %q and no error", exe, got, err, tc.want)
			}
		})
	}
}

func TestWinGetPackages_OfReadsNothingFromAMissingKey(t *testing.T) {
	t.Parallel()

	exe := filepath.Join(packageFolder(t), "phpv.exe")
	writeWinGetProgram(t, exe)

	got, err := NewWinGetPackages(`Software\phpv-test-` + rand.Text()).Of(exe)
	if got != "" || err != nil {
		t.Errorf("Of(%q) below a missing key = %q, %v, want no package and no error", exe, got, err)
	}
}

func TestWinGetPackages_OfSkipsAValueThatIsNoText(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"WinGetPackageIdentifier", "InstallLocation"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			folder := packageFolder(t)
			exe := filepath.Join(folder, "phpv.exe")
			writeWinGetProgram(t, exe)

			key := platformtest.NewUninstallKey(t)
			key.Add(wingetEntry, map[string]string{"WinGetPackageIdentifier": "joalvm.phpv", "InstallLocation": folder})
			key.SetBinary(wingetEntry, value, []byte(folder))

			got, err := NewWinGetPackages(key.Subkey).Of(exe)
			if got != "" || err != nil {
				t.Errorf("Of(%q) with %s as bytes = %q, %v, want no package and no error", exe, value, got, err)
			}
		})
	}
}

func TestWinGetPackages_OfFollowsTheLinkThatWinGetPutsOnThePath(t *testing.T) {
	t.Parallel()

	folder := packageFolder(t)
	exe := filepath.Join(folder, "phpv.exe")
	writeWinGetProgram(t, exe)

	links := filepath.Join(t.TempDir(), "WinGet", "Links")
	if err := os.MkdirAll(links, 0o750); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(links, "phpv.exe")
	if err := os.Symlink(exe, link); errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
		t.Skipf("a symbolic link needs Developer Mode or an elevated token, as WinGet's Links folder does: %v", err)
	} else if err != nil {
		t.Fatal(err)
	}

	key := platformtest.NewUninstallKey(t)
	key.Add(wingetEntry, map[string]string{"WinGetPackageIdentifier": "joalvm.phpv", "InstallLocation": folder})

	got, err := NewWinGetPackages(key.Subkey).Of(link)
	if got != "joalvm.phpv" || err != nil {
		t.Errorf("Of(%q), a link to %q, = %q, %v, want joalvm.phpv and no error", link, exe, got, err)
	}
}

// shortPath returns the 8.3 short name of the existing path, and skips the
// test when the volume keeps no short names.
func shortPath(t *testing.T, path string) string {
	t.Helper()

	long, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}

	buf := make([]uint16, windows.MAX_LONG_PATH)

	n, err := windows.GetShortPathName(long, &buf[0], uint32(len(buf)))
	if err != nil {
		t.Fatal(err)
	}

	short := windows.UTF16ToString(buf[:n])
	if strings.EqualFold(short, path) {
		t.Skipf("the volume of %s keeps no 8.3 short names", path)
	}

	return short
}

func TestWinGetPackages_OfMatchesAShortNameWithItsLongName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// short reports whether the program, and not the folder of the
		// package, is given by its short name.
		short bool
	}{
		{name: "a_short_folder_and_a_long_program", short: false},
		{name: "a_long_folder_and_a_short_program", short: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			folder := packageFolder(t)
			exe := filepath.Join(folder, "phpv.exe")
			writeWinGetProgram(t, exe)

			location := shortPath(t, folder)
			if tt.short {
				location, exe = folder, shortPath(t, exe)
			}

			key := platformtest.NewUninstallKey(t)
			key.Add(wingetEntry, map[string]string{"WinGetPackageIdentifier": "joalvm.phpv", "InstallLocation": location})

			got, err := NewWinGetPackages(key.Subkey).Of(exe)
			if got != "joalvm.phpv" || err != nil {
				t.Errorf("Of(%q) with the package in %q = %q, %v, want joalvm.phpv and no error", exe, location, got, err)
			}
		})
	}
}
