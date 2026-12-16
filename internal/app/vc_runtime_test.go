package app_test

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/platform"
)

// installerContent is the installer of the VC++ runtime that the fake
// server of vcWindows sends, and the only file vcWindows finds signed.
const installerContent = "the installer of the VC++ runtime"

// alreadyInstalled is what phpv install 8.5 prints on stdout when 8.5.13
// is installed and active.
const alreadyInstalled = "PHP 8.5.13 is already installed. Run phpv update 8.5 to get its latest patch.\n"

// vcMissing is the line of a PHP 8.5 that needs the runtime 14.40 on a
// Windows that has none.
const vcMissing = "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none.\n"

// vcWindows stands in for the VC++ runtime of Windows and its installer,
// through the system functions of app.Deps: every php.exe needs 14.40,
// and an installer that ends well installs 14.50.
type vcWindows struct {
	installed platform.LinkerVersion

	// unsigned refuses the signature of every file, original is the
	// OriginalFilename of every file, VC_redist.x64.exe when it is empty,
	// and exitCode is what the installer ends with.
	unsigned bool
	original string
	exitCode int

	// url is where a fake server sends the installer, and sent counts
	// what it sent.
	url  string
	sent *atomic.Int32

	// held holds each file that phpv held, verified each file whose
	// signature was checked, named each file whose OriginalFilename was
	// read, and runs the path and the arguments of each run of the
	// installer.
	held     []string
	verified []string
	named    []string
	runs     [][]string
}

// newVCWindows returns w with a fake server that sends the installer.
func newVCWindows(t *testing.T, w vcWindows) *vcWindows {
	t.Helper()

	sent := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		sent.Add(1)

		_, _ = rw.Write([]byte(installerContent))
	}))
	t.Cleanup(server.Close)

	w.url = server.URL + "/vc_redist.x64.exe"
	w.sent = sent

	return &w
}

func (w *vcWindows) checkVCRuntime(string) (platform.VCRuntime, error) {
	needed := platform.LinkerVersion{Major: 14, Minor: 40}
	enough := w.installed.Major == needed.Major && w.installed.Minor >= needed.Minor

	return platform.VCRuntime{Needed: needed, Installed: w.installed, Enough: enough}, nil
}

// holdFile holds the file for real, as phpv does, and records it. No other
// system can hold a file, so there it only records it.
func (w *vcWindows) holdFile(path string) (io.Closer, error) {
	w.held = append(w.held, path)

	held, err := platform.HoldFile(path)
	if errors.Is(err, errors.ErrUnsupported) {
		return io.NopCloser(nil), nil
	}

	return held, err
}

func (w *vcWindows) verifySignature(path, signer string) error {
	w.verified = append(w.verified, path)

	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	if w.unsigned || signer != "Microsoft Corporation" || string(content) != installerContent {
		return errors.New("the file is not signed by " + signer)
	}

	return nil
}

func (w *vcWindows) originalFilename(path string) (string, error) {
	w.named = append(w.named, path)

	if w.original != "" {
		return w.original, nil
	}

	return "VC_redist.x64.exe", nil
}

func (w *vcWindows) runElevated(path string, args []string) (int, error) {
	w.runs = append(w.runs, append([]string{path}, args...))

	switch w.exitCode {
	case 0, 3010, 1638:
		w.installed = platform.LinkerVersion{Major: 14, Minor: 50}
	}

	return w.exitCode, nil
}

// servedRuntime is vc_runtime in --json on a machine whose VC++ runtime
// serves every PHP, as machine.run gives it by default.
func servedRuntime() map[string]any {
	return map[string]any{"needed": "14.40", "installed": "14.44", "enough": true, "outcome": ""}
}

// presentComposer is composer in --json on a machine that has a
// composer.phar, so phpv install asks nothing about Composer.
func presentComposer() map[string]any {
	return map[string]any{"outcome": "present", "version": ""}
}

// typed returns what the user types in a terminal.
func typed(text string) *string {
	return &text
}

// lackingRuntime returns a machine where 8.5.13 is installed and active,
// on a Windows whose VC++ runtime is w.
func lackingRuntime(t *testing.T, w vcWindows) machine {
	t.Helper()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	m.activate(t, "8.5")
	m.windows = newVCWindows(t, w)

	// With a composer.phar there, phpv install has no Composer to offer.
	writePharOf(t, m, "a composer.phar, so that phpv offers no Composer")

	return m
}

// downloadingInstaller is the line that announces the download of the
// installer of w.
func downloadingInstaller(w *vcWindows) string {
	return "Downloading " + w.url + ".\n"
}

// vcWarning is the warning of a PHP 8.5 that does not start, with the
// link of the installer of w.
func vcWarning(w *vcWindows) string {
	return "PHP 8.5 does not start without the Visual C++ Redistributable. Install it from " + w.url + ".\n"
}

// assertInstallerRan fails unless phpv downloaded the installer once, held
// the file that it checked, ran it as administrator runs times with the
// flags of an install with no restart, and deleted it.
func assertInstallerRan(t *testing.T, w *vcWindows, runs int) {
	t.Helper()

	if w.sent.Load() != 1 || len(w.verified) != 1 {
		t.Fatalf("phpv downloaded the installer %d times and checked %q, want once", w.sent.Load(), w.verified)
	}

	if diff := cmp.Diff(w.verified, w.held); diff != "" {
		t.Errorf("the files that phpv held (-checked +held):\n%s", diff)
	}

	var want [][]string
	for range runs {
		want = append(want, []string{w.verified[0], "/install", "/passive", "/norestart"})
	}

	if diff := cmp.Diff(want, w.runs); diff != "" {
		t.Errorf("the runs of the installer (-want +got):\n%s", diff)
	}

	if _, err := os.Stat(w.verified[0]); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the installer %s stays after phpv ran: %v", w.verified[0], err)
	}
}

func TestVCRuntime_EnoughAsksNothing(t *testing.T) {
	t.Parallel()

	m := lackingRuntime(t, vcWindows{installed: platform.LinkerVersion{Major: 14, Minor: 44}})
	m.typed = typed("y\n")

	install := []string{"install", "8.5"}
	assertOutput(t, install, m.run(install...), printed(alreadyInstalled))

	assertJSON(t, m, install, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": true, "active": true, "source": "", "notices": []any{},
		"vc_runtime": servedRuntime(), "composer": presentComposer(),
	})

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv install with a runtime that serves PHP downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}

func TestVCRuntime_YesDownloadsChecksAndRunsTheInstaller(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		exitCode int
		outcome  func(w *vcWindows) string
	}{
		{name: "installed", exitCode: 0, outcome: func(*vcWindows) string {
			return "Installed the Visual C++ Redistributable.\n"
		}},
		{name: "restart_pending", exitCode: 3010, outcome: func(*vcWindows) string {
			return "Installed the Visual C++ Redistributable. Restart Windows to finish.\n"
		}},
		{name: "newer_present", exitCode: 1638, outcome: func(*vcWindows) string {
			return "Windows already has a newer Visual C++ Redistributable.\n"
		}},
		{name: "failed", exitCode: 1, outcome: func(w *vcWindows) string {
			return "phpv could not install the Visual C++ Redistributable.\n" + vcWarning(w)
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := lackingRuntime(t, vcWindows{exitCode: tc.exitCode})

			install := []string{"install", "8.5", "--yes"}
			assertOutput(t, install, m.run(install...), run{
				stdout: alreadyInstalled,
				stderr: vcMissing + downloadingInstaller(m.windows) + tc.outcome(m.windows),
			})

			assertInstallerRan(t, m.windows, 1)
		})
	}
}

func TestVCRuntime_FirstInstallOffersItAndHoldsTheOutcomeInJSON(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, server := newMachine(t, nil).serve(t, build)
	m.windows = newVCWindows(t, vcWindows{exitCode: 3010})
	writePharOf(t, m, "a composer.phar, so that phpv offers no Composer")

	assertJSON(t, m, []string{"install", "8.5", "--yes"}, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": false, "active": true, "source": server.URL + build.Path(),
		"notices":    []any{map[string]any{"code": "missing_dll", "extension": "intl"}},
		"vc_runtime": map[string]any{"needed": "14.40", "installed": "14.50", "enough": true, "outcome": "restart_pending"},
		"composer":   presentComposer(),
	})

	assertInstallerRan(t, m.windows, 1)
}

func TestVCRuntime_RefusedQuestionPrintsTheWarningAndTheLink(t *testing.T) {
	t.Parallel()

	m := lackingRuntime(t, vcWindows{}).in("es")
	m.typed = typed("no\n")

	install := []string{"install", "8.5"}
	assertOutput(t, install, m.run(install...), run{
		stdout: "PHP 8.5.13 ya está instalada. Ejecuta phpv update 8.5 para obtener su último parche.\n",
		stderr: "PHP 8.5 necesita el Visual C++ Redistributable 14.40 o posterior, y Windows no tiene ninguno.\n" +
			consoletest.Question("¿Instalar ahora el último Visual C++ Redistributable de Microsoft? Windows pide permisos de administrador.", "[sí/no]") +
			"PHP 8.5 no arranca sin el Visual C++ Redistributable. Instálalo desde " + m.windows.url + ".\n",
	})

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv install answered no downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}

func TestVCRuntime_BadSignatureNeverRunsTheInstallerAndDeletesIt(t *testing.T) {
	t.Parallel()

	m := lackingRuntime(t, vcWindows{unsigned: true})

	install := []string{"install", "8.5", "--yes"}
	assertOutput(t, install, m.run(install...), run{
		stdout: alreadyInstalled,
		stderr: vcMissing + downloadingInstaller(m.windows) +
			"The installer of the Visual C++ Redistributable is not signed by Microsoft Corporation, so phpv deleted it without running it.\n" +
			vcWarning(m.windows),
	})

	assertInstallerRan(t, m.windows, 0)
}

func TestVCRuntime_WithoutATerminalOrYesNothingIsAskedOrInstalled(t *testing.T) {
	t.Parallel()

	m := lackingRuntime(t, vcWindows{})

	install := []string{"install", "8.5"}
	assertOutput(t, install, m.run(install...), run{stdout: alreadyInstalled, stderr: vcMissing + vcWarning(m.windows)})

	assertJSON(t, m, install, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": true, "active": true, "source": "", "notices": []any{},
		"vc_runtime": map[string]any{"needed": "14.40", "installed": "", "enough": false, "outcome": "refused"},
		"composer":   presentComposer(),
	})

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv install without a terminal downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}

func TestVCRuntime_UpdateChecksTheRuntimeOfTheNewPatch(t *testing.T) {
	t.Parallel()

	m, server, builds := outdatedMachine(t)
	m.windows = newVCWindows(t, vcWindows{})

	update := []string{"update", "8.4", "--yes"}
	assertOutput(t, update, m.run(update...), run{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\n",
		stderr: "Downloading " + server.URL + builds[0].Path() + ".\n" +
			"PHP 8.4 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none.\n" +
			downloadingInstaller(m.windows) + "Installed the Visual C++ Redistributable.\n",
	})

	assertInstallerRan(t, m.windows, 1)
}

func TestVCRuntime_FirstInstallWithoutAnAnswerStopsBeforePHPStartsAndLeavesNothing(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, server := newMachine(t, nil).serve(t, build)
	m.windows = newVCWindows(t, vcWindows{})

	const message = "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none"

	install := []string{"install", "8.5"}
	hint := "Install it from " + m.windows.url + ", then run the command again"

	assertOutput(t, install, m.run(install...), failed(1,
		"Downloading "+server.URL+build.Path()+".\n"+vcMissing+consoletest.ErrorBlock(message, hint)))
	assertJSON(t, m, install, 1, errorJSON("vc_runtime_missing", message, hint))

	if _, err := os.Stat(m.version("8.5")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of 8.5 after phpv install stopped on the runtime: %v", err)
	}

	assertOutput(t, []string{"list"}, m.run("list"), printed("No PHP version is installed. Install one with phpv install 8.5.\n"))

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv install without an answer downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}

func TestVCRuntime_UpdateKeepsEveryPatchWhenTheRuntimeIsRefusedAndAsksOnce(t *testing.T) {
	t.Parallel()

	m, server, builds := outdatedMachine(t)
	m.windows = newVCWindows(t, vcWindows{installed: platform.LinkerVersion{Major: 14, Minor: 38}})
	m.typed = typed("n\n")

	kept := func(minor, patch string) string {
		return "PHP " + minor + " keeps " + patch + ", because its new patch needs the Visual C++ Redistributable 14.40 or newer. " +
			"Install it from " + m.windows.url + ", then run phpv update " + minor + " again.\n"
	}

	update := []string{"update"}
	assertOutput(t, update, m.run(update...), run{
		stdout: kept("8.4", "8.4.15") + kept("8.5", "8.5.12"),
		stderr: "Downloading " + server.URL + builds[0].Path() + ".\n" +
			"PHP 8.4 needs the Visual C++ Redistributable 14.40 or newer, and Windows has 14.38.\n" +
			consoletest.Question("Install the latest Visual C++ Redistributable from Microsoft now? Windows asks for administrator rights.", "[yes/no]") +
			"Downloading " + server.URL + builds[1].Path() + ".\n",
		code: 1,
	})

	assertOutput(t, []string{"list"}, m.run("list"), printed("  8.4  8.4.15\n* 8.5  8.5.12\n"))

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv update answered no downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}
