package installscript

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// wrapper is what a shell runs: the install script, as irm | iex runs it,
// then lines that tell how it ended and what it left in the shell. A script
// that fails must throw, so the catch sees it and the shell goes on. A script
// that calls exit ends the shell before AFTER-SCRIPT.
const wrapper = wrapperBody + `exit 0`

// wrapperBody is the wrapper up to its exit, so a test that adds lines to
// what the shell prints puts them before it.
const wrapperBody = `try { Invoke-Expression ([IO.File]::ReadAllText($env:PHPV_TEST_SCRIPT)); 'RESULT: ok' } ` +
	`catch { 'RESULT: failed: ' + $_.Exception.Message }; ` +
	`'AFTER-SCRIPT'; 'EAP=' + $ErrorActionPreference; ` +
	`'LEAK=' + @(Get-Variable machine,arch,releases,phpvHome,work,target,bin -ErrorAction SilentlyContinue).Count; `

// managed lists the variables a scenario decides, in capitals. The shell of a
// test never inherits them from the machine that runs the tests. PSModulePath
// is one: a shell started from PowerShell 7 hands its module folders to
// Windows PowerShell, which then cannot load its own utility cmdlets.
func managed() []string {
	return []string{
		"PSMODULEPATH", "PHPV_HOME", "PHPV_RELEASES_URL", "LOCALAPPDATA", "TEMP", "TMP",
		"PROCESSOR_ARCHITECTURE", "PROCESSOR_ARCHITEW6432", "NO_PROXY",
		"PHPV_TEST_SCRIPT", "PHPV_STANDIN_LOG", "PHPV_STANDIN_EXIT",
		"PHPV_TEST_FAIL_FRESH", "PHPV_TEST_FAIL_ASIDE", "PHPV_TEST_FAIL_TARGET", "PHPV_TEST_FAIL_OLD",
		"PHPV_TEST_TLS", "PHPV_TEST_CERT", "PHPV_INSTALL_RETRY_MS",
	}
}

// utf8Output makes the shell print in UTF-8, so a path with letters beyond
// ASCII, like the ones of a scenario, reads back as it is.
const utf8Output = `[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false; `

// shell is a PowerShell that runs the script.
type shell struct {
	name string
	path string
}

// shells returns every PowerShell the script runs in: Windows PowerShell 5.1,
// which comes with Windows, and PowerShell 7, which the runners of CI and
// most developer machines have. A machine without PowerShell 7 skips it.
func shells(t *testing.T) []shell {
	t.Helper()

	windows, err := exec.LookPath("powershell.exe")
	if err != nil {
		t.Fatalf("find Windows PowerShell: %v", err)
	}

	found := []shell{{name: "powershell", path: windows}}

	pwsh, err := exec.LookPath("pwsh.exe")
	if err != nil {
		t.Log("PowerShell 7 is not installed: the script does not run in it here")

		return found
	}

	return append(found, shell{name: "pwsh", path: pwsh})
}

// shell32 returns the Windows PowerShell of 32 bits, which a 64-bit Windows
// keeps for old scripts. It reports the architecture of the machine only in
// PROCESSOR_ARCHITEW6432. A machine without it skips the test.
func shell32(t *testing.T) shell {
	t.Helper()

	path := filepath.Join(os.Getenv("SystemRoot"), "SysWOW64", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("Windows PowerShell of 32 bits is not here: %v", err)
	}

	return shell{name: "powershell32", path: path}
}

// eachShell runs test once in every PowerShell, as a subtest each.
func eachShell(t *testing.T, test func(t *testing.T, sh shell)) {
	t.Helper()

	for _, sh := range shells(t) {
		t.Run(sh.name, func(t *testing.T) { test(t, sh) })
	}
}

// standIn returns the bytes of the phpv.exe that stands in for phpv: a
// program that logs what it runs with and exits as the test asks.
func standIn(t *testing.T) []byte {
	t.Helper()

	data, err := os.ReadFile(os.Getenv(standInVariable))
	if err != nil {
		t.Fatalf("read the stand-in phpv.exe: %v", err)
	}

	return data
}

// phpvOf returns the content of the phpv.exe in the zip of arch: the stand-in
// with the architecture after it, which does not change how it runs.
func phpvOf(t *testing.T, arch string) string {
	t.Helper()

	return string(standIn(t)) + arch
}

// zipsOf returns the zip of each of archs, which holds the phpv.exe of phpvOf.
func zipsOf(t *testing.T, archs ...string) map[string][]byte {
	t.Helper()

	zips := make(map[string][]byte, len(archs))
	for _, arch := range archs {
		zips[arch] = selfupdatetest.PhpvZip(t, phpvOf(t, arch))
	}

	return zips
}

// scenario is a fake release, a phpv folder and the variables a shell runs
// the script with.
type scenario struct {
	shell   shell
	release selfupdatetest.Release
	server  *selfupdatetest.Server

	// home is the phpv folder PHPV_HOME names, which may not exist yet. Like
	// every folder of a scenario, its name holds a space and letters beyond
	// ASCII, as a user's folder may.
	home string

	// temp is the temporary folder of the shell. The script must leave
	// nothing in it.
	temp string

	// log is where the stand-in writes the arguments it runs with.
	log string

	// env holds the variables the shell gets, over those it inherits.
	env map[string]string

	// prelude is what the shell runs before every command, like the lines
	// that make it trust the certificate of a test server.
	prelude string
}

// newScenario starts a fake release page whose latest release has zips, and
// the variables of a 64-bit machine with PHPV_HOME set.
func newScenario(t *testing.T, sh shell, zips map[string][]byte) *scenario {
	t.Helper()

	root := t.TempDir()
	release := selfupdatetest.Release{Version: "v0.1.1", Zips: zips}
	server := selfupdatetest.NewServer(t, release)

	script, err := filepath.Abs("install.ps1")
	if err != nil {
		t.Fatalf("find install.ps1: %v", err)
	}

	s := &scenario{
		shell:   sh,
		release: release,
		server:  server,
		home:    filepath.Join(root, "mi home ñandú"),
		temp:    filepath.Join(root, "mi temp ñandú"),
		log:     filepath.Join(root, "mi standin ñandú.log"),
	}

	if err := os.Mkdir(s.temp, 0o700); err != nil {
		t.Fatalf("create the temporary folder: %v", err)
	}

	s.env = map[string]string{
		"PHPV_HOME":              s.home,
		"PHPV_RELEASES_URL":      server.URL,
		"LOCALAPPDATA":           filepath.Join(root, "mi local ñandú"),
		"TEMP":                   s.temp,
		"TMP":                    s.temp,
		"PROCESSOR_ARCHITECTURE": "AMD64",
		"NO_PROXY":               "127.0.0.1,localhost",
		"PHPV_TEST_SCRIPT":       script,
		"PHPV_STANDIN_LOG":       s.log,

		// A few milliseconds, so no test waits the 150 that a real retry does.
		"PHPV_INSTALL_RETRY_MS": "5",
	}

	return s
}

// environ returns the variables of the shell: those the machine has, except
// the ones a scenario decides, then the ones it sets.
func (s *scenario) environ() []string {
	decided := make(map[string]bool)
	for _, name := range managed() {
		decided[name] = true
	}

	var env []string

	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !decided[strings.ToUpper(name)] {
			env = append(env, entry)
		}
	}

	for name, value := range s.env {
		env = append(env, name+"="+value)
	}

	return env
}

// plain is the script as irm | iex runs it, with nothing around it: a failure
// that nothing catches ends the command with an exit code.
const plain = `Invoke-Expression ([IO.File]::ReadAllText($env:PHPV_TEST_SCRIPT))`

// run runs the script in the wrapper and returns everything it printed. A
// shell that ends with an error is no failure of the run: the output tells
// what happened.
func (s *scenario) run(t *testing.T) string {
	t.Helper()

	out, _ := s.command(t, wrapper)

	return out
}

// runPlain runs the script with nothing around it, and returns everything it
// printed and the exit code of the shell.
func (s *scenario) runPlain(t *testing.T) (output string, code int) {
	t.Helper()

	return s.command(t, plain)
}

// command runs command in the shell, after the output encoding and the
// prelude of the scenario, with the variables of the scenario.
func (s *scenario) command(t *testing.T, command string) (output string, code int) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, s.shell.path, "-NoProfile", "-NonInteractive", "-Command", utf8Output+s.prelude+command)
	cmd.Env = s.environ()
	cmd.Dir = filepath.Dir(s.temp)

	out, err := cmd.CombinedOutput()

	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(out), exit.ExitCode()
	}

	if err != nil {
		t.Fatalf("run %s: %v\n%s", s.shell.name, err, out)
	}

	return string(out), 0
}

// phpv returns where the script puts phpv.exe.
func (s *scenario) phpv() string {
	return filepath.Join(s.home, "bin", "phpv.exe")
}

// installPhpv puts an older phpv.exe, with the content content, and a file
// phpv keeps next to it, in the phpv folder.
func (s *scenario) installPhpv(t *testing.T, content []byte) {
	t.Helper()

	for path, data := range map[string][]byte{
		s.phpv():                          content,
		filepath.Join(s.home, "php.toml"): []byte("memory_limit = '1G'\n"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("create the folder of %s: %v", path, err)
		}

		if err := os.WriteFile(path, data, 0o700); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}

// files returns every file under the phpv folder, by its path inside it.
func (s *scenario) files(t *testing.T) map[string]string {
	t.Helper()

	found := make(map[string]string)

	err := filepath.WalkDir(s.home, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(s.home, path)
		if err != nil {
			return err
		}

		found[filepath.ToSlash(rel)] = string(data)

		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("list the files of %s: %v", s.home, err)
	}

	return found
}

// standInLog returns the arguments each run of the stand-in phpv.exe had.
func (s *scenario) standInLog(t *testing.T) []string {
	t.Helper()

	data, err := os.ReadFile(s.log)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		t.Fatalf("read the log of the stand-in: %v", err)
	}

	return strings.Split(strings.TrimSpace(string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))), "\n")
}

// assertClean fails the test when the script left its work folder in the
// temporary folder.
func (s *scenario) assertClean(t *testing.T) {
	t.Helper()

	entries, err := os.ReadDir(s.temp)
	if err != nil {
		t.Fatalf("list the temporary folder: %v", err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "phpv-install-") {
			t.Errorf("the script left %s in the temporary folder", entry.Name())
		}
	}
}

// assertShellIntact fails the test when the shell did not get to its last
// lines, or the script changed it: it calls exit, leaves ErrorActionPreference
// on Stop, or leaves a variable behind.
func assertShellIntact(t *testing.T, output string) {
	t.Helper()

	for _, want := range []string{"AFTER-SCRIPT", "EAP=Continue", "LEAK=0"} {
		if !strings.Contains(output, want) {
			t.Errorf("the shell printed no %q after the script:\n%s", want, output)
		}
	}
}

// assertInstalled fails the test when the script did not end well.
func assertInstalled(t *testing.T, output string) {
	t.Helper()

	assertShellIntact(t, output)

	if !strings.Contains(output, "RESULT: ok") {
		t.Errorf("the script did not end well:\n%s", output)
	}
}

// assertFailed fails the test when the script did not fail with an error that
// holds each of wants.
func assertFailed(t *testing.T, output string, wants ...string) {
	t.Helper()

	assertShellIntact(t, output)

	_, message, found := strings.Cut(output, "RESULT: failed: ")
	if !found {
		t.Fatalf("the script did not fail:\n%s", output)
	}

	message, _, _ = strings.Cut(message, "AFTER-SCRIPT")

	for _, want := range wants {
		if !strings.Contains(message, want) {
			t.Errorf("the error does not hold %q:\n%s", want, message)
		}
	}
}

// assertRequests fails the test when the server did not get want, in order.
func assertRequests(t *testing.T, server *selfupdatetest.Server, want []string) {
	t.Helper()

	if diff := cmp.Diff(want, server.Requests()); diff != "" {
		t.Errorf("requests of the script (-want +got):\n%s", diff)
	}
}
