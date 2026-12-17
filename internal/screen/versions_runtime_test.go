package screen

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/versions"
)

// runtimeInstaller is the installer of the VC++ runtime that the fake server
// of runtimeStand serves.
const runtimeInstaller = "the installer of the VC++ runtime"

// windows stands in for the VC++ runtime of Windows and its installer: every
// PHP needs 14.40, the machine has 14.38, and an installer that ends with code 0
// leaves it with 14.50.
type windows struct {
	mu        sync.Mutex
	installed platform.LinkerVersion
	exit      int
	runs      int
}

// check is the check of the runtime that a php.exe needs.
func (w *windows) check(string) (platform.VCRuntime, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	needed := platform.LinkerVersion{Major: 14, Minor: 40}

	return platform.VCRuntime{Needed: needed, Installed: w.installed, Enough: w.installed.Minor >= needed.Minor}, nil
}

// run is the run of the installer as administrator.
func (w *windows) run(string, []string) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.runs++

	if w.exit == 0 {
		w.installed = platform.LinkerVersion{Major: 14, Minor: 50}
	}

	return w.exit, nil
}

// runtimeStand returns what makes the machine of a test the one that the
// windows w describes, with an installer to download.
func runtimeStand(t *testing.T, w *windows) stand {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = rw.Write([]byte(runtimeInstaller))
	}))
	t.Cleanup(server.Close)

	return stand{options: func(o *versions.Options) {
		o.CheckVCRuntime = w.check
		o.HoldFile = func(string) (io.Closer, error) { return io.NopCloser(nil), nil }
		o.VerifySignature = func(string, string) error { return nil }
		o.OriginalFilename = func(string) (string, error) { return "VC_redist.x64.exe", nil }
		o.RunElevated = w.run
		o.VCRuntimeURLs = []string{server.URL + "/vc_redist.x64.exe"}
	}}
}

func TestVersions_TheVCRuntimeThatIsOldIsAskedAbout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		answers  []string
		exit     int
		wantRuns int
		wantSay  []string
		installs bool
	}{
		{name: "a_no", answers: []string{"n"}, wantSay: []string{"necesita el Visual C++ Redistributable 14.40", "› ○ 8.6", "se puede instalar"}},
		{name: "a_yes", answers: []string{"s", "n"}, wantRuns: 1, wantSay: []string{"LISTO  PHP 8.6.0 instalada.", "› ● 8.6"}, installs: true},
		{name: "a_yes_and_an_installer_that_fails", answers: []string{"s"}, exit: 1603, wantRuns: 1, wantSay: []string{"necesita el Visual C++ Redistributable 14.40", "› ○ 8.6", "se puede instalar"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := &windows{installed: platform.LinkerVersion{Major: 14, Minor: 38}, exit: tt.exit}
			m := newMachineWith(t, spanish, approvedScene(), runtimeStand(t, w))

			after := changed(t, m, []string{"enter"}, tt.answers...)
			mustSay(t, after, tt.wantSay...)

			if w.runs != tt.wantRuns {
				t.Errorf("the installer ran %d times, want %d", w.runs, tt.wantRuns)
			}

			installed, _ := installedOf(t, m)
			if got := slices.Contains(installed, "8.6"); got != tt.installs {
				t.Errorf("8.6 installed = %v, want %v", got, tt.installs)
			}
		})
	}
}

// TestVersions_TheQuestionOfAChangeWaitsForTheOneThatIsOpen asks to quit before the
// install asks about the runtime: the yes that the user meant for one question
// must never reach the other.
func TestVersions_TheQuestionOfAChangeWaitsForTheOneThatIsOpen(t *testing.T) {
	t.Parallel()

	w := &windows{installed: platform.LinkerVersion{Major: 14, Minor: 38}}
	d := driven(t, versionsOpen(t, newMachineWith(t, spanish, approvedScene(), runtimeStand(t, w)), 80, 24), nil)

	d.press("enter", "q")

	d.until(func(m Model) bool { return m.work.asked != nil })
	mustSay(t, d.m, "¿Salir y cancelar el cambio en curso?")

	d.press("n")
	mustSay(t, d.m, "Visual C++ Redistributable")

	if !asking(d.m) {
		t.Errorf("the question of the install did not come after the other one was answered:\n%s", on(d.m))
	}

	d.press("n")

	if d.finish(); w.runs != 0 {
		t.Errorf("the installer ran %d times, want none: no answer was a yes", w.runs)
	}
}
