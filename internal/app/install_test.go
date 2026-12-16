package app_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// fakeBuild returns a fake build of PHP patch, like 8.5.13: the fake PHP
// as php.exe, a php.ini-development that ends with extra, the product
// version file that readPatch reads, and in ext the DLL of every
// extension of the first global layer but intl.
func fakeBuild(t *testing.T, patch, extra string) phpbuildtest.Build {
	t.Helper()

	program, err := os.ReadFile(phpexectest.Build(t))
	if err != nil {
		t.Fatalf("read the fake PHP: %v", err)
	}

	files := map[string][]byte{
		"php.exe":             program,
		"php.ini-development": []byte("[PHP]\nengine = On\n" + extra),
		productVersionFile:    []byte(patch),
	}

	for _, name := range []string{"curl", "fileinfo", "mbstring", "openssl", "sodium", "zip"} {
		file := "php_" + name + ".dll"
		files["ext/"+file] = platformtest.PE{Exports: []string{"get_module"}}.Bytes(file)
	}

	return phpbuildtest.Build{Version: patch, Compiler: "vs17", Files: files}
}

// serve returns the machine with downloads.php.net served by a fake
// server that publishes builds.
func (m machine) serve(t *testing.T, builds ...phpbuildtest.Build) (machine, *phpbuildtest.Server) {
	t.Helper()

	server := phpbuildtest.NewServer(t, builds...)
	m.downloadsURL = server.URL

	return m, server
}

func (m machine) version(minor string) string {
	return filepath.Join(m.root, "versions", minor)
}

// assertNothingInstalled fails when minor has a folder, when a version
// is active, or when versions holds what a failed run must not leave.
func assertNothingInstalled(t *testing.T, m machine, minor string) {
	t.Helper()

	for _, path := range []string{m.version(minor), m.current()} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s exists after a failed install: %v", path, err)
		}
	}

	entries, err := os.ReadDir(filepath.Join(m.root, "versions"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "escape.txt" {
			t.Errorf("a failed install left %s in the versions folder", entry.Name())
		}
	}
}

func TestInstall_FirstVersionTellsWhereItIsAndBecomesActive(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, server := newMachine(t, nil).serve(t, build)

	install := []string{"install", "8.5"}
	assertOutput(t, install, m.run(install...), run{
		stdout: "Installed PHP 8.5.13 in " + m.version("8.5") + ".\nPHP 8.5 is the active version now.\n",
		stderr: "Downloading " + server.URL + build.Path() + ".\n" +
			"PHP 8.5 skips intl, which the global layer turns on: its build has no php_intl.dll.\n",
	})

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.13\n"))

	ini, err := os.ReadFile(filepath.Join(m.version("8.5"), "php.ini"))
	if err != nil || !strings.Contains(string(ini), "\nextension=php_curl.dll\n") || strings.Contains(string(ini), "extension=php_intl.dll") {
		t.Errorf("the php.ini of 8.5 = %q, %v, want curl and no intl from the first global layer", ini, err)
	}

	assertJSON(t, m, install, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": true, "active": true, "source": "", "notices": []any{},
		"vc_runtime": servedRuntime(), "composer": map[string]any{"outcome": "refused", "version": ""},
	})
}

func TestInstall_ASecondVersionLeavesTheActiveOne(t *testing.T) {
	t.Parallel()

	m, _ := newMachine(t, nil).in("es").serve(t, fakeBuild(t, "8.4.16", ""), fakeBuild(t, "8.5.13", ""))

	m.succeed(t, "install", "8.4")

	got := m.run("install", "8.5")
	if want := "PHP 8.5.13 instalada en " + m.version("8.5") + ".\n"; got.code != 0 || got.stdout != want {
		t.Errorf("phpv install 8.5 after 8.4 = %+v, want stdout %q", got, want)
	}

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.4.16\n"))
}

func TestInstall_AnInstalledVersionSaysSoAndBecomesActiveWhenNoneIs(t *testing.T) {
	t.Parallel()

	// Without downloads.php.net: an installed version needs no download.
	m := newMachine(t, map[string]string{"8.5": "8.5.1"})
	m.downloadsURL = phpbuildtest.NewServer(t).URL + "missing/"

	install := []string{"install", "8.5"}
	assertOutput(t, install, m.run(install...),
		printed("PHP 8.5.1 is already installed. Run phpv update 8.5 to get its latest patch.\nPHP 8.5 is the active version now.\n"))
	assertOutput(t, install, m.in("es").run(install...),
		printed("PHP 8.5.1 ya está instalada. Ejecuta phpv update 8.5 para obtener su último parche.\n"))
	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.1\n"))
}

func TestInstall_AFailedDownloadLeavesNothing(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")

	failures := []struct {
		name    string
		failure phpbuildtest.Failure
	}{
		{name: "wrong_checksum", failure: phpbuildtest.WrongChecksum},
		{name: "cut_download", failure: phpbuildtest.CutBody},
		{name: "server_error", failure: phpbuildtest.ServerError},
	}

	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, server := newMachine(t, nil).serve(t, build)
			server.Fail(build.Path(), tc.failure)

			// The build is not in releases/archives/ yet, its next source, and
			// the fake servers have no mirror: the error names that last URL.
			official, archive := server.URL+build.Path(), server.URL+"releases/archives/"+build.File()
			lines := "Downloading " + official + ".\n" + official + " failed; trying the next source.\nDownloading " + archive + ".\n" +
				"phpv: could not download " + archive + ". phpv tried " + official + ", " + archive + "."

			got := m.run("install", "8.5")
			if got.code != 1 || !strings.HasPrefix(got.stderr, lines) {
				t.Errorf("phpv install 8.5 of a download that fails as %s = %+v, want exit 1 and %q", tc.name, got, lines)
			}

			assertCode(t, m, []string{"install", "8.5"}, "download_failed")
			assertNothingInstalled(t, m, "8.5")
		})
	}
}

// assertCode fails unless phpv args --json exits 1 with the error code.
func assertCode(t *testing.T, m machine, args []string, code string) {
	t.Helper()

	got := m.run(append(args, "--json")...)
	if got.code != 1 || got.stderr != "" || !strings.Contains(got.stdout, `"code": "`+code+`"`) {
		t.Errorf("phpv %v --json = %+v, want exit 1 and code %q", args, got, code)
	}
}

func TestInstall_ABuildThatFailsItsChecksLeavesNothing(t *testing.T) {
	t.Parallel()

	unsafe := fakeBuild(t, "8.5.13", "")
	unsafe.Files["../escape.txt"] = []byte("out of the staging folder")

	m, _ := newMachine(t, nil).serve(t, fakeBuild(t, "8.5.13", "phpv_test.startup_error = broken on purpose\n"))
	got := m.run("install", "8.5")

	want := "phpv: PHP 8.5 does not start with its new php.ini: Warning: PHP Startup: broken on purpose in Unknown on line 0. " +
		"Fix what PHP names in the global layer or in the layer of PHP 8.5, then run the command again.\n"
	if got.code != 1 || !strings.HasSuffix(got.stderr, want) {
		t.Errorf("phpv install 8.5 of a build PHP does not start with = %+v, want exit 1 and %q", got, want)
	}

	assertCode(t, m, []string{"install", "8.5"}, "php_startup_failed")
	assertNothingInstalled(t, m, "8.5")

	m, _ = newMachine(t, nil).serve(t, unsafe)
	assertCode(t, m, []string{"install", "8.5"}, "unexpected")
	assertNothingInstalled(t, m, "8.5")
}

func TestInstall_TwoAtOnceInstallTheVersionOnce(t *testing.T) {
	t.Parallel()

	m, _ := newMachine(t, nil).serve(t, fakeBuild(t, "8.5.13", ""))

	// The second run waits for the lock until the first ends. On a machine
	// under load an install takes seconds, so the wait is far longer than
	// the 10 seconds of production, which a run that works never spends.
	m.lockWait = 2 * time.Minute

	runs := make([]run, 2)

	var wg sync.WaitGroup

	for i := range runs {
		wg.Go(func() { runs[i] = m.run("install", "8.5") })
	}

	wg.Wait()

	installed := 0

	for _, got := range runs {
		if got.code != 0 {
			t.Errorf("phpv install 8.5 beside another = %+v, want exit 0", got)
		}

		if strings.HasPrefix(got.stdout, "Installed PHP 8.5.13") {
			installed++
		}
	}

	if installed != 1 {
		t.Errorf("two phpv install 8.5 at once installed %d times, want once: %+v", installed, runs)
	}

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.13\n"))
}
