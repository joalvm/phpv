package phpini

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// stageBuild stages a fake build of minor in h, with the DLL of each name
// of dlls, as install and update stage a new patch before it takes its
// place. It returns the staging folder.
func stageBuild(t *testing.T, h home.Home, minor string, dlls map[string]platformtest.PE) string {
	t.Helper()

	staging, err := h.NewStaging(minor)
	if err != nil {
		t.Fatalf("NewStaging(%q) error = %v", minor, err)
	}

	writeBuild(t, staging.Dir(), phpexectest.Build(t), dlls)

	return staging.Dir()
}

func TestGenerate_ChecksTheStagedDLLsAndNamesNoStagingPath(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	// Only the staged patch of 8.5 has opcache, so a check against the ext
	// folder of the installed 8.5 fails to load it.
	dir := stageBuild(t, h, "8.5", map[string]platformtest.PE{"gd": moduleDLL(), "opcache": zendDLL()})
	putLayer(t, h.GlobalLayerPath(), "[extensions]\ngd = true\nopcache = true\n")

	installed := snapshot(t, versionFolder(t, h, "8.5"))

	got, err := s.Generate(t.Context(), "8.5", dir)
	if err != nil {
		t.Fatalf("Generate(8.5, %s) error = %v", dir, err)
	}

	if diff := cmp.Diff(GenerateResult{}, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Generate(8.5) result (-want +got):\n%s", diff)
	}

	text := readFile(t, filepath.Join(dir, "php.ini"))
	if Edited(text) {
		t.Errorf("Edited of the generated php.ini = true, want false:\n%s", text)
	}

	// PHP reads ext beside the php.exe that runs, so the same php.ini
	// serves the staging folder, the version folder and current.
	for _, line := range []string{`extension_dir = "ext"`, "extension=php_gd.dll", "zend_extension=php_opcache.dll"} {
		if !strings.Contains(string(text), "\n"+line+"\n") {
			t.Errorf("generated php.ini = %q, want the line %s", text, line)
		}
	}

	if strings.Contains(string(text), filepath.Base(dir)) {
		t.Errorf("generated php.ini = %q, want no path of the staging folder %s", text, dir)
	}

	if diff := cmp.Diff(installed, snapshot(t, versionFolder(t, h, "8.5"))); diff != "" {
		t.Errorf("Generate changed the installed 8.5 (-before +after):\n%s", diff)
	}

	assertNoTempFiles(t, dir)
}

func TestGenerate_SkipsAGlobalExtensionTheBuildLacks(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	dir := stageBuild(t, h, "8.5", map[string]platformtest.PE{"gd": moduleDLL()})
	phpexectest.LeaveOut(t, dir, "Zend OPcache")
	putLayer(t, h.GlobalLayerPath(), "[extensions]\ngd = true\nopcache = true\n")

	got, err := s.Generate(t.Context(), "8.5", dir)
	if err != nil {
		t.Fatalf("Generate(8.5, %s) error = %v", dir, err)
	}

	want := GenerateResult{Skipped: []SkippedExtension{{Version: "8.5", Extension: "opcache"}}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Generate(8.5) result (-want +got):\n%s", diff)
	}

	text := string(readFile(t, filepath.Join(dir, "php.ini")))
	if !strings.Contains(text, "\nextension=php_gd.dll\n") || strings.Contains(text, "opcache") {
		t.Errorf("generated php.ini = %q, want gd and no opcache", text)
	}
}

// brokenStartup writes a global layer that PHP fails to start with.
func brokenStartup(t *testing.T, h home.Home) {
	t.Helper()

	putLayer(t, h.GlobalLayerPath(), "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n")
}

// xdebugOn writes a layer of 8.5 that turns on xdebug.
func xdebugOn(t *testing.T, h home.Home) {
	t.Helper()

	putLayer(t, filepath.Join(h.ConfigDir(), "8.5.toml"), "[extensions]\nxdebug = true\n")
}

func TestGenerate_WritesNoPHPIniWhenItRefusesTheBuild(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		minor string
		setup func(*testing.T, home.Home)
		match func(err error) bool
	}{
		{
			name:  "startup_failure",
			minor: "8.5",
			setup: brokenStartup,
			match: func(err error) bool {
				checkErr, ok := errors.AsType[*CheckError](err)
				isBroken := func(line string) bool { return strings.Contains(line, "PHP Startup: broken on purpose") }

				return ok && checkErr.Version == "8.5" && slices.ContainsFunc(checkErr.Err.Lines, isBroken)
			},
		},
		{
			// The installed 8.5 has xdebug, and the staged patch does not.
			name:  "version_extension_the_build_lacks",
			minor: "8.5",
			setup: xdebugOn,
			match: func(err error) bool {
				missing, ok := errors.AsType[*MissingDLLError](err)
				return ok && *missing == MissingDLLError{Version: "8.5", Extension: "xdebug"}
			},
		},
		{
			name:  "global_layer_that_is_not_toml",
			minor: "8.5",
			setup: brokenLayer("global.toml"),
			match: func(err error) bool { return errors.Is(err, ErrSyntax) },
		},
		{
			name:  "version_layer_that_is_not_toml",
			minor: "8.5",
			setup: brokenLayer("8.5.toml"),
			match: func(err error) bool { return errors.Is(err, ErrSyntax) },
		},
		{
			name:  "not_a_version",
			minor: "8",
			match: func(err error) bool {
				_, ok := errors.AsType[*home.VersionError](err)
				return ok
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			dir := stageBuild(t, h, "8.5", map[string]platformtest.PE{"gd": moduleDLL()})

			if tc.setup != nil {
				tc.setup(t, h)
			}

			if _, err := s.Generate(t.Context(), tc.minor, dir); !tc.match(err) {
				t.Errorf("Generate(%s, %s) error = %v, want the %s error", tc.minor, dir, err, tc.name)
			}

			if _, err := os.Stat(filepath.Join(dir, "php.ini")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("php.ini of the staged build: stat error = %v, want none written", err)
			}

			assertNoTempFiles(t, dir)
		})
	}
}
