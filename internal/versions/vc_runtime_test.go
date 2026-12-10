package versions

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/platform"
)

// installerContent is the installer of the VC++ runtime that
// installerServer serves, and the only file fakeWindows finds signed.
const installerContent = "the installer of the VC++ runtime"

// fakeWindows stands in for the VC++ runtime of Windows and its
// installer, through the system functions of Options. The php.exe of each
// minor version needs the runtime that needs gives it, 14.40 when needs
// has none. An installer that ends well installs 14.50.
type fakeWindows struct {
	installed platform.LinkerVersion
	needs     map[string]platform.LinkerVersion
	checkErr  error

	// unsigned refuses the signature of every file; exitCode and runErr
	// are what the run of the installer returns, and breakErr what every
	// check returns after it.
	unsigned bool
	exitCode int
	runErr   error
	breakErr error

	// verified holds each file whose signature was checked, and runs the
	// path and the arguments of each run of the installer.
	verified []string
	runs     [][]string
}

func (w *fakeWindows) checkVCRuntime(phpExe string) (platform.VCRuntime, error) {
	if w.checkErr != nil {
		return platform.VCRuntime{}, w.checkErr
	}

	needed, ok := w.needs[filepath.Base(filepath.Dir(phpExe))]
	if !ok {
		needed = platform.LinkerVersion{Major: 14, Minor: 40}
	}

	enough := w.installed.Major == needed.Major && w.installed.Minor >= needed.Minor

	return platform.VCRuntime{Needed: needed, Installed: w.installed, Enough: enough}, nil
}

func (w *fakeWindows) verifySignature(path, signer string) error {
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

func (w *fakeWindows) runElevated(path string, args []string) (int, error) {
	w.runs = append(w.runs, append([]string{path}, args...))
	w.checkErr = w.breakErr

	if w.runErr != nil {
		return 0, w.runErr
	}

	switch w.exitCode {
	case 0, 3010, 1638:
		w.installed = platform.LinkerVersion{Major: 14, Minor: 50}
	}

	return w.exitCode, nil
}

// options returns the Options of a Service whose system is w, and that
// downloads the installer from url.
func (w *fakeWindows) options(url string) Options {
	return Options{
		ProductVersion:  readPatch,
		CheckVCRuntime:  w.checkVCRuntime,
		VerifySignature: w.verifySignature,
		RunElevated:     w.runElevated,
		Client:          download.New(download.Options{Backoff: time.Millisecond}),
		VCRuntimeURL:    url,
	}
}

// installerServer serves installerContent, and returns its URL and the
// number of times the server sent it.
func installerServer(t *testing.T) (string, *atomic.Int32) {
	t.Helper()

	sent := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/vc_redist.x64.exe" {
			http.NotFound(w, r)

			return
		}

		sent.Add(1)

		_, _ = w.Write([]byte(installerContent))
	}))
	t.Cleanup(server.Close)

	return server.URL + "/vc_redist.x64.exe", sent
}

// enoughRuntime is the check of a machine whose runtime serves every PHP.
func enoughRuntime(string) (platform.VCRuntime, error) {
	return platform.VCRuntime{
		Needed:    platform.LinkerVersion{Major: 14, Minor: 40},
		Installed: platform.LinkerVersion{Major: 14, Minor: 44},
		Enough:    true,
	}, nil
}

func TestCheckVCRuntime_SaysWhatPHPNeedsAndWhatWindowsHas(t *testing.T) {
	t.Parallel()

	needed := platform.LinkerVersion{Major: 14, Minor: 40}

	tests := []struct {
		name      string
		installed platform.LinkerVersion
		want      vcRuntimeResult
	}{
		{
			name:      "enough",
			installed: platform.LinkerVersion{Major: 14, Minor: 44},
			want:      vcRuntimeResult{Needed: "14.40", Installed: "14.44", Enough: true, minor: "8.5", needed: needed},
		},
		{
			name:      "old",
			installed: platform.LinkerVersion{Major: 14, Minor: 38},
			want:      vcRuntimeResult{Needed: "14.40", Installed: "14.38", minor: "8.5", needed: needed},
		},
		{
			name: "missing",
			want: vcRuntimeResult{Needed: "14.40", minor: "8.5", needed: needed},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := &fakeWindows{installed: tc.installed}

			got, err := New(newFolder(t, nil), w.options("https://example.test/vc_redist.x64.exe")).checkVCRuntime([]string{"8.5"})
			if err != nil {
				t.Fatalf("checkVCRuntime(8.5) error = %v", err)
			}

			tc.want.link = "https://example.test/vc_redist.x64.exe"
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(vcRuntimeResult{})); diff != "" {
				t.Errorf("checkVCRuntime(8.5) (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCheckVCRuntime_ReturnsTheVersionThatTheRuntimeServesWorst(t *testing.T) {
	t.Parallel()

	v := func(major, minor int) platform.LinkerVersion {
		return platform.LinkerVersion{Major: major, Minor: minor}
	}

	tests := []struct {
		name      string
		installed platform.LinkerVersion
		needs     map[string]platform.LinkerVersion
		minors    []string
		want      string
	}{
		{name: "both_served", installed: v(14, 50), needs: map[string]platform.LinkerVersion{"8.4": v(14, 30), "8.5": v(14, 40)},
			minors: []string{"8.4", "8.5"}, want: "8.5"},
		{name: "both_served_in_the_other_order", installed: v(14, 50), needs: map[string]platform.LinkerVersion{"8.4": v(14, 30), "8.5": v(14, 40)},
			minors: []string{"8.5", "8.4"}, want: "8.5"},
		{name: "one_not_served", installed: v(14, 44), needs: map[string]platform.LinkerVersion{"8.4": v(14, 40), "8.5": v(14, 50)},
			minors: []string{"8.4", "8.5"}, want: "8.5"},
		{name: "not_served_before_a_newer_need", installed: v(15, 0), needs: map[string]platform.LinkerVersion{"8.4": v(14, 40), "8.5": v(15, 0)},
			minors: []string{"8.5", "8.4"}, want: "8.4"},
		{name: "none_served_newer_major", installed: v(13, 0), needs: map[string]platform.LinkerVersion{"8.4": v(15, 0), "8.5": v(14, 50)},
			minors: []string{"8.5", "8.4"}, want: "8.4"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := &fakeWindows{installed: tc.installed, needs: tc.needs}

			got, err := New(newFolder(t, nil), w.options("")).checkVCRuntime(tc.minors)
			if err != nil || got.minor != tc.want {
				t.Errorf("checkVCRuntime(%v) = %+v, %v, want the check of %s", tc.minors, got, err, tc.want)
			}
		})
	}
}

func TestCheckVCRuntime_StopsOnACheckThatFails(t *testing.T) {
	t.Parallel()

	broken := errors.New("php.exe is not a PE file")
	w := &fakeWindows{checkErr: broken}

	if got, err := New(newFolder(t, nil), w.options("")).checkVCRuntime([]string{"8.5"}); !errors.Is(err, broken) {
		t.Errorf("checkVCRuntime(8.5) = %+v, %v, want %v", got, err, broken)
	}
}

func TestInstallVCRuntime_OutcomeFollowsTheInstaller(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		windows   fakeWindows
		missing   bool
		want      vcOutcome
		installed string
		runs      int
	}{
		{name: "installed", want: vcInstalled, installed: "14.50", runs: 1},
		{name: "restart_pending", windows: fakeWindows{exitCode: 3010}, want: vcRestartPending, installed: "14.50", runs: 1},
		{name: "newer_present", windows: fakeWindows{exitCode: 1638}, want: vcNewerPresent, installed: "14.50", runs: 1},
		{name: "installer_fails", windows: fakeWindows{exitCode: 1}, want: vcFailed, runs: 1},
		{name: "uac_prompt_refused", windows: fakeWindows{runErr: errors.New("the user refused the UAC prompt")}, want: vcFailed, runs: 1},
		{name: "bad_signature", windows: fakeWindows{unsigned: true}, want: vcBadSignature},
		{name: "download_fails", missing: true, want: vcFailed},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			url, _ := installerServer(t)
			if tc.missing {
				url += ".missing"
			}

			w := &tc.windows

			got, announced := installRuntimeOf85(t, New(newFolder(t, nil), w.options(url)))
			if got.Outcome != tc.want || got.Installed != tc.installed || got.Enough != (tc.installed != "") || got.minor != "8.5" {
				t.Errorf("installVCRuntime = %+v, want outcome %q and runtime %q installed", got, tc.want, tc.installed)
			}

			if diff := cmp.Diff([]string{url}, announced); diff != "" {
				t.Errorf("installVCRuntime announced (-want +got):\n%s", diff)
			}

			assertInstallerRuns(t, w, tc.runs)
		})
	}
}

// installRuntimeOf85 checks the runtime of 8.5 with s, installs it, and
// returns the result and the URLs that the install announced.
func installRuntimeOf85(t *testing.T, s *Service) (vcRuntimeResult, []string) {
	t.Helper()

	vc, err := s.checkVCRuntime([]string{"8.5"})
	if err != nil {
		t.Fatalf("checkVCRuntime(8.5) error = %v", err)
	}

	var announced []string

	got, err := s.installVCRuntime(t.Context(), vc, func(url string) error {
		announced = append(announced, url)

		return nil
	})
	if err != nil {
		t.Fatalf("installVCRuntime error = %v", err)
	}

	return got, announced
}

// assertInstallerRuns fails unless the installer ran runs times, from the
// file whose signature was checked, with the flags of an install with no
// restart, and unless that file and its folder are gone.
func assertInstallerRuns(t *testing.T, w *fakeWindows, runs int) {
	t.Helper()

	if len(w.runs) != runs {
		t.Fatalf("the installer ran %d times (%q), want %d", len(w.runs), w.runs, runs)
	}

	for _, run := range w.runs {
		want := []string{w.verified[0], "/install", "/passive", "/norestart"}
		if diff := cmp.Diff(want, run); diff != "" {
			t.Errorf("the run of the installer (-want +got):\n%s", diff)
		}
	}

	for _, path := range w.verified {
		if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the folder of the installer %s stays after the install: %v", path, err)
		}
	}
}

func TestInstallVCRuntime_ReturnsACheckThatFailsAfterTheInstaller(t *testing.T) {
	t.Parallel()

	url, _ := installerServer(t)
	broken := errors.New("vcruntime140.dll is not a PE file")
	w := &fakeWindows{breakErr: broken}
	s := New(newFolder(t, nil), w.options(url))

	vc, err := s.checkVCRuntime([]string{"8.5"})
	if err != nil {
		t.Fatalf("checkVCRuntime(8.5) error = %v", err)
	}

	if got, err := s.installVCRuntime(t.Context(), vc, func(string) error { return nil }); !errors.Is(err, broken) {
		t.Errorf("installVCRuntime with a runtime that cannot be read after the installer = %+v, %v, want %v", got, err, broken)
	}

	assertInstallerRuns(t, w, 1)
}

func TestInstallVCRuntime_StopsWhenTheAnnouncementFails(t *testing.T) {
	t.Parallel()

	url, sent := installerServer(t)
	w := &fakeWindows{}
	s := New(newFolder(t, nil), w.options(url))
	closed := errors.New("stderr is closed")

	_, err := s.installVCRuntime(t.Context(), vcRuntimeResult{minor: "8.5"}, func(string) error { return closed })
	if !errors.Is(err, closed) || sent.Load() != 0 || len(w.runs) != 0 {
		t.Errorf("installVCRuntime with a failing announcement = %v, %d downloads, %d runs, want %v and nothing done",
			err, sent.Load(), len(w.runs), closed)
	}
}
