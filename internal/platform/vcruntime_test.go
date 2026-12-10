package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestCheckVCRuntime_ComparesTheRuntimeAsPHPDoes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		php     platformtest.PE
		runtime platformtest.PE
		want    VCRuntime
	}{
		{
			name:    "same_toolset",
			php:     platformtest.PE{LinkerMajor: 14, LinkerMinor: 44},
			runtime: platformtest.PE{LinkerMajor: 14, LinkerMinor: 44},
			want: VCRuntime{
				Needed:    LinkerVersion{Major: 14, Minor: 40},
				Installed: LinkerVersion{Major: 14, Minor: 44},
				Enough:    true,
			},
		},
		{
			name:    "older_runtime_of_the_same_ten",
			php:     platformtest.PE{LinkerMajor: 14, LinkerMinor: 51},
			runtime: platformtest.PE{LinkerMajor: 14, LinkerMinor: 50},
			want: VCRuntime{
				Needed:    LinkerVersion{Major: 14, Minor: 50},
				Installed: LinkerVersion{Major: 14, Minor: 50},
				Enough:    true,
			},
		},
		{
			name:    "runtime_of_a_newer_ten",
			php:     platformtest.PE{LinkerMajor: 14, LinkerMinor: 44},
			runtime: platformtest.PE{LinkerMajor: 14, LinkerMinor: 50},
			want: VCRuntime{
				Needed:    LinkerVersion{Major: 14, Minor: 40},
				Installed: LinkerVersion{Major: 14, Minor: 50},
				Enough:    true,
			},
		},
		{
			name:    "runtime_of_an_older_ten",
			php:     platformtest.PE{LinkerMajor: 14, LinkerMinor: 51},
			runtime: platformtest.PE{LinkerMajor: 14, LinkerMinor: 44},
			want: VCRuntime{
				Needed:    LinkerVersion{Major: 14, Minor: 50},
				Installed: LinkerVersion{Major: 14, Minor: 44},
			},
		},
		{
			name:    "runtime_of_another_major",
			php:     platformtest.PE{LinkerMajor: 14, LinkerMinor: 44},
			runtime: platformtest.PE{LinkerMajor: 15},
			want: VCRuntime{
				Needed:    LinkerVersion{Major: 14, Minor: 40},
				Installed: LinkerVersion{Major: 15},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			phpExe, systemDir := writePHP(t, tc.php)
			platformtest.WritePE(t, filepath.Join(systemDir, "vcruntime140.dll"), tc.runtime)

			got, err := CheckVCRuntime(phpExe, systemDir)
			if err != nil {
				t.Fatalf("CheckVCRuntime(%q, %q) error = %v", phpExe, systemDir, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("CheckVCRuntime(%q, %q) (-want +got):\n%s", phpExe, systemDir, diff)
			}
		})
	}
}

func TestCheckVCRuntime_MissingDLLIsNotEnough(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		systemDir func(systemDir string) string
	}{
		{name: "DLL_missing", systemDir: func(systemDir string) string { return systemDir }},
		{name: "system_folder_missing", systemDir: func(systemDir string) string { return filepath.Join(systemDir, "missing") }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			phpExe, systemDir := writePHP(t, platformtest.PE{LinkerMajor: 14, LinkerMinor: 44})
			systemDir = tc.systemDir(systemDir)

			got, err := CheckVCRuntime(phpExe, systemDir)
			if want := (VCRuntime{Needed: LinkerVersion{Major: 14, Minor: 40}}); err != nil || got != want {
				t.Errorf("CheckVCRuntime(%q, %q) = %+v, %v, want %+v, nil", phpExe, systemDir, got, err, want)
			}
		})
	}
}

func TestCheckVCRuntime_BrokenDLLIsAnError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		write func(path string) error
	}{
		{name: "not_a_PE_file", write: func(path string) error {
			return os.WriteFile(path, []byte(strings.Repeat("not a DLL\n", 20)), 0o600)
		}},
		{name: "a_folder", write: func(path string) error { return os.Mkdir(path, 0o750) }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			phpExe, systemDir := writePHP(t, platformtest.PE{LinkerMajor: 14, LinkerMinor: 44})

			dll := filepath.Join(systemDir, "vcruntime140.dll")
			if err := tc.write(dll); err != nil {
				t.Fatalf("write %s: %v", dll, err)
			}

			if got, err := CheckVCRuntime(phpExe, systemDir); err == nil {
				t.Errorf("CheckVCRuntime(%q, %q) = %+v, want an error", phpExe, systemDir, got)
			}
		})
	}
}

func TestCheckVCRuntime_PHPThatCannotBeReadIsAnError(t *testing.T) {
	t.Parallel()

	phpExe, systemDir := writePHP(t, platformtest.PE{LinkerMajor: 14, LinkerMinor: 44})
	platformtest.WritePE(t, filepath.Join(systemDir, "vcruntime140.dll"), platformtest.PE{LinkerMajor: 14, LinkerMinor: 44})

	if err := os.WriteFile(phpExe, []byte("#!/bin/sh\necho 8.5.13\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", phpExe, err)
	}

	if got, err := CheckVCRuntime(phpExe, systemDir); err == nil {
		t.Errorf("CheckVCRuntime(%q, %q) with a php.exe that is not a PE file = %+v, want an error", phpExe, systemDir, got)
	}

	missing := filepath.Join(filepath.Dir(phpExe), "missing", "php.exe")

	if got, err := CheckVCRuntime(missing, systemDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("CheckVCRuntime(%q, %q) = %+v, %v, want an error that matches fs.ErrNotExist",
			missing, systemDir, got, err)
	}
}

func TestCheckSystemVCRuntime_ComparesWithTheRuntimeOfTheSystemFolder(t *testing.T) {
	t.Parallel()

	phpExe, _ := writePHP(t, platformtest.PE{LinkerMajor: 14, LinkerMinor: 44})

	got, err := CheckSystemVCRuntime(phpExe)

	dir, dirErr := SystemDir()
	if dirErr != nil {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("CheckSystemVCRuntime(%q) = %+v, %v, want an error that matches errors.ErrUnsupported", phpExe, got, err)
		}

		return
	}

	want, wantErr := CheckVCRuntime(phpExe, dir)
	if err != nil || wantErr != nil || got != want {
		t.Errorf("CheckSystemVCRuntime(%q) = %+v, %v, want %+v, %v, as CheckVCRuntime with %s", phpExe, got, err, want, wantErr, dir)
	}
}

// writePHP writes a php.exe built by the linker of php in a folder with
// spaces and non-ASCII letters, creates an empty system folder beside it,
// and returns both paths.
func writePHP(t *testing.T, php platformtest.PE) (phpExe, systemDir string) {
	t.Helper()

	root := t.TempDir()
	versionDir := filepath.Join(root, "phpv ñandú", "versions", "8.5")
	systemDir = filepath.Join(root, "System32")

	for _, dir := range []string{versionDir, systemDir} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}

	phpExe = filepath.Join(versionDir, "php.exe")
	platformtest.WritePE(t, phpExe, php)

	return phpExe, systemDir
}
