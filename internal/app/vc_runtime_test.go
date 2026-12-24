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

// alreadyInstalled is the line that ends phpv install 8.5 when 8.5.13 is
// installed and active, read with collapsed.
const alreadyInstalled = "DONE PHP 8.5.13 is already installed."

// vcMissing is the line of a PHP 8.5 that needs the runtime 14.40 on a
// Windows that has none, read with collapsed.
const vcMissing = "WARNING PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none."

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

// vcWarning is the lines of a PHP 8.5 that does not start, with the link of
// the installer of w, read with collapsed.
func vcWarning(w *vcWindows) []string {
	return []string{"WARNING PHP 8.5 does not start without the Visual C++ Redistributable.", "→ Install it from " + w.url}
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

// keptForRuntime returns the lines of phpv update when no runtime serves the
// new patch of 8.4 and 8.5: warnings, which tell why, then 8.4 and 8.5 kept,
// and for each version a warning and the way to update it once the runtime
// is there, read with collapsed.
func keptForRuntime(w *vcWindows, warnings ...string) []string {
	lines := append([]string{}, warnings...)

	lines = append(lines, "PHP 8.4 8.4.15 KEPT", "PHP 8.5 8.5.12 KEPT")

	for _, kept := range [][2]string{{"8.4", "8.4.15"}, {"8.5", "8.5.12"}} {
		lines = append(lines,
			"WARNING PHP "+kept[0]+" keeps "+kept[1]+", because its new patch needs the Visual C++ Redistributable 14.40 or newer.",
			"→ Install it from "+w.url+", then run phpv update "+kept[0]+" again")
	}

	return lines
}

func TestVCRuntime_EnoughAsksNothing(t *testing.T) {
	t.Parallel()

	m := lackingRuntime(t, vcWindows{installed: platform.LinkerVersion{Major: 14, Minor: 44}})
	m.typed = typed("y\n")

	install := []string{"install", "8.5"}
	assertShowsWithStderr(t, install, m.run(install...), run{}, alreadyInstalled)

	assertJSON(t, m, install, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": true, "repaired": false, "backup": nil, "active": true, "activated": false, "source": "", "notices": []any{},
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
		outcome  func(w *vcWindows) []string
	}{
		{name: "installed", exitCode: 0, outcome: func(*vcWindows) []string {
			return []string{"Visual C++ Redistributable 14.50 INSTALLED"}
		}},
		{name: "restart_pending", exitCode: 3010, outcome: func(*vcWindows) []string {
			return []string{"Visual C++ Redistributable 14.50 INSTALLED", "WARNING Restart Windows to finish installing the Visual C++ Redistributable."}
		}},
		{name: "newer_present", exitCode: 1638, outcome: func(*vcWindows) []string {
			return []string{"WARNING Windows already has a newer Visual C++ Redistributable.", "Visual C++ Redistributable 14.50 DONE"}
		}},
		{name: "failed", exitCode: 1, outcome: func(w *vcWindows) []string {
			return append([]string{"WARNING phpv could not install the Visual C++ Redistributable."}, vcWarning(w)...)
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := lackingRuntime(t, vcWindows{exitCode: tc.exitCode})

			install := []string{"install", "8.5", "--yes"}
			want := append(append([]string{vcMissing}, tc.outcome(m.windows)...), alreadyInstalled)
			assertShowsWithStderr(t, install, m.run(install...), run{}, want...)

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
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": false, "repaired": false, "backup": nil, "active": true, "activated": true, "source": server.URL + build.Path(),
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
	asked := consoletest.Question("¿Instalar ahora el último Visual C++ Redistributable de Microsoft? Windows pide permisos de administrador.", "[sí/no]")
	assertShowsWithStderr(t, install, m.run(install...), run{stderr: asked},
		"AVISO PHP 8.5 necesita el Visual C++ Redistributable 14.40 o posterior, y Windows no tiene ninguno.",
		"AVISO PHP 8.5 no arranca sin el Visual C++ Redistributable.", "→ Instálalo desde "+m.windows.url, "LISTO PHP 8.5.13 ya está instalada.")

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv install answered no downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}

func TestVCRuntime_BadSignatureNeverRunsTheInstallerAndDeletesIt(t *testing.T) {
	t.Parallel()

	m := lackingRuntime(t, vcWindows{unsigned: true})

	install := []string{"install", "8.5", "--yes"}
	want := append([]string{vcMissing, "WARNING The installer of the Visual C++ Redistributable is not signed by Microsoft Corporation, so phpv deleted it without running it."},
		vcWarning(m.windows)...)
	assertShowsWithStderr(t, install, m.run(install...), run{}, append(want, alreadyInstalled)...)

	assertInstallerRan(t, m.windows, 0)
}

func TestVCRuntime_WithoutATerminalOrYesNothingIsAskedOrInstalled(t *testing.T) {
	t.Parallel()

	m := lackingRuntime(t, vcWindows{})

	install := []string{"install", "8.5"}
	assertShowsWithStderr(t, install, m.run(install...), run{}, append(append([]string{vcMissing}, vcWarning(m.windows)...), alreadyInstalled)...)

	assertJSON(t, m, install, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": true, "repaired": false, "backup": nil, "active": true, "activated": false, "source": "", "notices": []any{},
		"vc_runtime": map[string]any{"needed": "14.40", "installed": "", "enough": false, "outcome": "refused"},
		"composer":   presentComposer(),
	})

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv install without a terminal downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}

func TestVCRuntime_UpdateChecksTheRuntimeOfTheNewPatch(t *testing.T) {
	t.Parallel()

	m, _, _ := outdatedMachine(t)
	m.windows = newVCWindows(t, vcWindows{})

	update := []string{"update", "8.4", "--yes"}
	assertShowsWithStderr(t, update, m.run(update...), run{},
		"WARNING PHP 8.4 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none.",
		"Visual C++ Redistributable 14.50 INSTALLED", "PHP 8.4 8.4.15 → 8.4.16 UPDATED", "DONE 1 update installed.")

	assertInstallerRan(t, m.windows, 1)
}

func TestVCRuntime_FirstInstallWithoutAnAnswerStopsBeforePHPStartsAndLeavesNothing(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, _ := newMachine(t, nil).serve(t, build)
	m.windows = newVCWindows(t, vcWindows{})

	const message = "PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none"

	install := []string{"install", "8.5"}
	hint := "Install it from " + m.windows.url + ", then run the command again"

	assertShowsWithStderr(t, install, m.run(install...), run{code: 1, stderr: consoletest.ErrorBlock(message, hint)},
		"INFO Installing PHP 8.5.13 for Windows x64.", "Download the zip", "Check its SHA-256", vcMissing)
	assertJSON(t, m, install, 1, errorJSON("vc_runtime_missing", message, hint))

	if _, err := os.Stat(m.version("8.5")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of 8.5 after phpv install stopped on the runtime: %v", err)
	}

	assertPrintedGolden(t, m.run("list"))

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv install without an answer downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}

func TestVCRuntime_UpdateKeepsEveryPatchWhenTheRuntimeIsRefusedAndAsksOnce(t *testing.T) {
	t.Parallel()

	m, _, _ := outdatedMachine(t)
	m.windows = newVCWindows(t, vcWindows{installed: platform.LinkerVersion{Major: 14, Minor: 38}})
	m.typed = typed("n\n")

	update := []string{"update"}
	asked := consoletest.Question("Install the latest Visual C++ Redistributable from Microsoft now? Windows asks for administrator rights.", "[yes/no]")
	assertShowsWithStderr(t, update, m.run(update...), run{code: 1, stderr: asked},
		keptForRuntime(m.windows, "WARNING PHP 8.4 needs the Visual C++ Redistributable 14.40 or newer, and Windows has 14.38.")...)

	assertPrintedGolden(t, m.run("list"))

	if m.windows.sent.Load() != 0 || len(m.windows.runs) != 0 {
		t.Errorf("phpv update answered no downloaded %d installers and ran %d", m.windows.sent.Load(), len(m.windows.runs))
	}
}
