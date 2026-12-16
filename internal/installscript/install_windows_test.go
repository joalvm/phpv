package installscript

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// standInVariable holds the path of the stand-in phpv.exe that TestMain
// builds once for every test.
const standInVariable = "PHPV_INSTALLSCRIPT_STANDIN"

// TestMain builds the stand-in phpv.exe, a program of its own, and runs the
// tests. The tests start PowerShell, so run them with -parallel 4 on a small
// machine.
func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "phpv-standin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create the folder of the stand-in:", err)

		return 1
	}

	defer func() { _ = os.RemoveAll(dir) }()

	exe := filepath.Join(dir, "phpv.exe")

	if out, err := exec.Command("go", "build", "-o", exe, "./testdata/standin").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build the stand-in: %v\n%s", err, out)

		return 1
	}

	if err := os.Setenv(standInVariable, exe); err != nil {
		fmt.Fprintln(os.Stderr, "pass the stand-in to the tests:", err)

		return 1
	}

	return m.Run()
}

func TestInstall_PutsThePhpvOfTheMachineInBinAndRunsSetup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{name: "x64", env: map[string]string{"PROCESSOR_ARCHITECTURE": "AMD64"}, want: "amd64"},
		{name: "ARM64", env: map[string]string{"PROCESSOR_ARCHITECTURE": "ARM64"}, want: "arm64"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				s := newScenario(t, sh, zipsOf(t, "amd64", "arm64"))
				maps.Copy(s.env, tc.env)

				output := s.run(t)

				assertInstalled(t, output)
				want := map[string]string{"bin/phpv.exe": phpvOf(t, tc.want)}

				if diff := cmp.Diff(want, s.files(t)); diff != "" {
					t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
				}

				assertRequests(t, s.server, []string{
					selfupdatetest.LatestChecksumsPath, s.release.ChecksumsPath(), s.release.ZipPath(tc.want),
				})

				if diff := cmp.Diff([]string{"setup"}, s.standInLog(t)); diff != "" {
					t.Errorf("what phpv ran with (-want +got):\n%s", diff)
				}

				s.assertClean(t)
			})
		})
	}
}

// A shell of 64 bits gets the variables of its machine from Windows, which
// moves PROCESSOR_ARCHITEW6432 into PROCESSOR_ARCHITECTURE as it starts, so
// the test cannot set both. A shell of 32 bits is the only one that has both.
func TestInstall_A32BitShellInstallsThePhpvOfTheMachine(t *testing.T) {
	t.Parallel()

	arch := runtime.GOARCH
	s := newScenario(t, shell32(t), zipsOf(t, "amd64", "arm64"))

	// Windows turns the architecture of the machine, which the shell gets
	// in this variable, into the two a shell of 32 bits sees: x86 in
	// PROCESSOR_ARCHITECTURE, and the machine in PROCESSOR_ARCHITEW6432.
	s.env["PROCESSOR_ARCHITECTURE"] = strings.ToUpper(arch)

	assertInstalled(t, s.run(t))

	want := map[string]string{"bin/phpv.exe": phpvOf(t, arch)}
	if diff := cmp.Diff(want, s.files(t)); diff != "" {
		t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
	}
}

func TestInstall_WithoutPhpvHomeUsesTheLocalAppDataFolder(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		delete(s.env, "PHPV_HOME")
		s.home = filepath.Join(s.env["LOCALAPPDATA"], "phpv")

		assertInstalled(t, s.run(t))

		want := map[string]string{"bin/phpv.exe": phpvOf(t, "amd64")}
		if diff := cmp.Diff(want, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
		}
	})
}

func TestInstall_AcceptsAReleasesURLWithATrailingSlash(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.env["PHPV_RELEASES_URL"] += "/"

		assertInstalled(t, s.run(t))
		assertRequests(t, s.server, []string{
			selfupdatetest.LatestChecksumsPath, s.release.ChecksumsPath(), s.release.ZipPath("amd64"),
		})
	})
}

// A release lists install.ps1 in checksums.txt, so the signature of the file
// covers the script. The script finds its zip among the lines wherever the
// line of install.ps1 is.
func TestInstall_FindsItsZipInAChecksumsThatAlsoNamesInstallPs1(t *testing.T) {
	t.Parallel()

	script := selfupdatetest.Sum([]byte("the install script")) + "  install.ps1\n"

	tests := []struct {
		name string
		text func(zips string) string
	}{
		{name: "before the zips", text: func(zips string) string { return script + zips }},
		{name: "after the zips", text: func(zips string) string { return zips + script }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				s := newScenario(t, sh, zipsOf(t, "amd64"))
				s.server.Serve(s.release.ChecksumsPath(), tc.text(s.release.Checksums()))

				assertInstalled(t, s.run(t))

				want := map[string]string{"bin/phpv.exe": phpvOf(t, "amd64")}
				if diff := cmp.Diff(want, s.files(t)); diff != "" {
					t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
				}

				s.assertClean(t)
			})
		})
	}
}

func TestInstall_ReplacesAnOlderPhpvAndKeepsTheRest(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, []byte("the older phpv"))

		assertInstalled(t, s.run(t))

		want := map[string]string{
			"bin/phpv.exe": phpvOf(t, "amd64"),
			"php.toml":     "memory_limit = '1G'\n",
		}
		if diff := cmp.Diff(want, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
		}
	})
}

func TestInstall_ReplacesAPhpvThatIsRunning(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, standIn(t))
		keepRunning(t, s.phpv())

		assertInstalled(t, s.run(t))

		want := map[string]string{
			"bin/phpv.exe":     phpvOf(t, "amd64"),
			"bin/phpv.exe.old": string(standIn(t)),
			"php.toml":         "memory_limit = '1G'\n",
		}
		if diff := cmp.Diff(want, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
		}
	})
}

func TestInstall_AReplaceThatFailsLeavesNoTemporaryFileInBin(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, standIn(t))

		// Neither the phpv.exe that runs nor the .old that runs can be
		// overwritten, so the script has no way to put the new one.
		old := s.phpv() + ".old"
		if err := os.WriteFile(old, standIn(t), 0o700); err != nil {
			t.Fatalf("write %s: %v", old, err)
		}

		keepRunning(t, s.phpv())
		keepRunning(t, old)

		before := s.files(t)

		assertFailed(t, s.run(t))

		if diff := cmp.Diff(before, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-before +after):\n%s", diff)
		}

		s.assertClean(t)
	})
}

// keepRunning starts the stand-in at path as a phpv that stays open, and
// stops it when the test ends.
func keepRunning(t *testing.T, path string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), path, "hold")

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("open the input of the running phpv: %v", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("open the output of the running phpv: %v", err)
	}

	if err := cmd.Start(); err != nil {
		t.Fatalf("start the running phpv: %v", err)
	}

	t.Cleanup(func() {
		_ = stdin.Close()
		_, _ = io.Copy(io.Discard, stdout)
		_ = cmd.Wait()
	})

	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("the running phpv said %q, error %v", line, err)
	}
}

func TestInstall_AFailingSetupFailsTheScript(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.env["PHPV_STANDIN_EXIT"] = "3"

		output := s.run(t)

		assertFailed(t, output, "phpv setup failed with exit code 3")

		if diff := cmp.Diff([]string{"setup"}, s.standInLog(t)); diff != "" {
			t.Errorf("what phpv ran with (-want +got):\n%s", diff)
		}

		s.assertClean(t)
	})
}

func TestInstall_ACommandThatFailsEndsTheShellWithAnErrorCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want int
	}{
		{name: "a good install", want: 0},
		{name: "a setup that exits 1", env: map[string]string{"PHPV_STANDIN_EXIT": "1"}, want: 1},
		{name: "a server that is not there", env: map[string]string{"PHPV_RELEASES_URL": "http://127.0.0.1:1"}, want: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				s := newScenario(t, sh, zipsOf(t, "amd64"))
				maps.Copy(s.env, tc.env)

				output, code := s.runPlain(t)

				if (code != 0) != (tc.want != 0) {
					t.Errorf("the shell ended with the exit code %d, want %d:\n%s", code, tc.want, output)
				}
			})
		})
	}
}

func TestInstall_AFirstInstallThatFailsLeavesNoPhpvFolder(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.server.Fail(s.release.ZipPath("amd64"), selfupdatetest.WrongChecksum)

		assertFailed(t, s.run(t), "does not match its SHA-256 checksum")

		if _, err := os.Stat(s.home); !os.IsNotExist(err) {
			t.Errorf("Stat(%s) error = %v, want the folder not to exist", s.home, err)
		}
	})
}

func TestInstall_A32BitMachineMakesNoRequest(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.env["PROCESSOR_ARCHITECTURE"] = "x86"

		assertFailed(t, s.run(t), "64-bit Windows")
		assertRequests(t, s.server, nil)
	})
}

func TestInstall_MakesAPhpvFolderThatOtherUsersCannotChange(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		// A folder like C:\phpv takes from the root of the drive that
		// Authenticated Users may change what it holds.
		open := filepath.Join(t.TempDir(), "abierta ñandú")
		platformtest.OpenFolder(t, open)

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.home = filepath.Join(open, "herramientas", "phpv")
		s.env["PHPV_HOME"] = s.home

		assertInstalled(t, s.run(t))

		// Whoever can rename the folder above can put their own phpv in its
		// place.
		above := filepath.Dir(s.home)

		for _, folder := range []string{above, s.home, filepath.Join(s.home, "bin")} {
			got := platformtest.ReadAccess(t, folder)
			if _, open := got.Allowed[platformtest.Everyone]; open || got.Allowed[platformtest.UserSID(t)] == 0 {
				t.Errorf("the access list of %s = %s, want the user let in and Everyone not", folder, got.SDDL)
			}
		}

		for _, folder := range []string{above, s.home} {
			if got := platformtest.ReadAccess(t, folder); !got.Protected {
				t.Errorf("the access list of %s = %s, want one that takes nothing from its parent", folder, got.SDDL)
			}
		}
	})
}
