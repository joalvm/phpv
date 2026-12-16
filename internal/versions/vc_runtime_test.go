package versions

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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
// minor version, installed or staged, needs the runtime that needs gives
// it, 14.40 when needs has none. An installer that ends well installs
// 14.50.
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

	// holdErr is what holding the installer returns, and releaseErr what
	// releasing it returns.
	holdErr    error
	releaseErr error

	// original is the OriginalFilename of every file, VC_redist.x64.exe
	// when it is empty, and nameErr what reading it returns.
	original string
	nameErr  error

	// checked holds the php.exe of each check of the runtime, held each
	// file that was held, verified each file whose signature was checked,
	// named each file whose OriginalFilename was read, and runs the path
	// and the arguments of each run of the installer. events is the order
	// of the calls on the installer: hold, verify, name, run and release.
	checked  []string
	held     []string
	verified []string
	named    []string
	runs     [][]string
	events   []string

	// onRun is what a run of the installer does to the world besides the
	// runtime, like making a php.exe that waited for it start.
	onRun func()
}

func (w *fakeWindows) checkVCRuntime(phpExe string) (platform.VCRuntime, error) {
	w.checked = append(w.checked, phpExe)

	if w.checkErr != nil {
		return platform.VCRuntime{}, w.checkErr
	}

	needed, ok := w.needs[strings.TrimPrefix(filepath.Base(filepath.Dir(phpExe)), ".tmp-")]
	if !ok {
		needed = platform.LinkerVersion{Major: 14, Minor: 40}
	}

	enough := w.installed.Major == needed.Major && w.installed.Minor >= needed.Minor

	return platform.VCRuntime{Needed: needed, Installed: w.installed, Enough: enough}, nil
}

// holdFile records that path was held, and refuses with holdErr. What it
// returns records the release, and whether the file was still there.
func (w *fakeWindows) holdFile(path string) (io.Closer, error) {
	w.events = append(w.events, "hold")
	w.held = append(w.held, path)

	if w.holdErr != nil {
		return nil, w.holdErr
	}

	return release{windows: w, path: path}, nil
}

// release is the hold of fakeWindows on one file.
type release struct {
	windows *fakeWindows
	path    string
}

func (r release) Close() error {
	event := "release"
	if _, err := os.Stat(r.path); err != nil {
		event = "release of a file that is gone"
	}

	r.windows.events = append(r.windows.events, event)

	return r.windows.releaseErr
}

func (w *fakeWindows) verifySignature(path, signer string) error {
	w.events = append(w.events, "verify")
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

func (w *fakeWindows) originalFilename(path string) (string, error) {
	w.events = append(w.events, "name")
	w.named = append(w.named, path)

	if w.nameErr != nil {
		return "", w.nameErr
	}

	if w.original != "" {
		return w.original, nil
	}

	return "VC_redist.x64.exe", nil
}

func (w *fakeWindows) runElevated(path string, args []string) (int, error) {
	w.events = append(w.events, "run")
	w.runs = append(w.runs, append([]string{path}, args...))
	w.checkErr = w.breakErr

	if w.onRun != nil {
		w.onRun()
	}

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
		ProductVersion:   readPatch,
		CheckVCRuntime:   w.checkVCRuntime,
		HoldFile:         w.holdFile,
		VerifySignature:  w.verifySignature,
		OriginalFilename: w.originalFilename,
		RunElevated:      w.runElevated,
		Client:           download.New(download.Options{Backoff: time.Millisecond}),
		VCRuntimeURLs:    []string{url},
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

func TestVCRuntimeOf_SaysWhatPHPNeedsAndWhatWindowsHas(t *testing.T) {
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
			h := newFolder(t, nil)

			got, err := New(h, w.options("https://example.test/vc_redist.x64.exe")).vcRuntimeOf("8.5")
			if err != nil {
				t.Fatalf("vcRuntimeOf(8.5) error = %v", err)
			}

			tc.want.link = "https://example.test/vc_redist.x64.exe"
			tc.want.phpExe = filepath.Join(h.VersionsDir(), "8.5", "php.exe")

			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(vcRuntimeResult{})); diff != "" {
				t.Errorf("vcRuntimeOf(8.5) (-want +got):\n%s", diff)
			}
		})
	}
}

func TestVCRuntimeOf_StopsOnACheckThatFails(t *testing.T) {
	t.Parallel()

	broken := errors.New("php.exe is not a PE file")
	w := &fakeWindows{checkErr: broken}

	if got, err := New(newFolder(t, nil), w.options("")).vcRuntimeOf("8.5"); !errors.Is(err, broken) {
		t.Errorf("vcRuntimeOf(8.5) = %+v, %v, want %v", got, err, broken)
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
		{name: "another_signed_program", windows: fakeWindows{original: "Cmd.Exe.MUI"}, want: vcNotTheRuntime},
		{name: "name_in_another_case", windows: fakeWindows{original: "vc_redist.X64.EXE"}, want: vcInstalled, installed: "14.50", runs: 1},
		{name: "name_cannot_be_read", windows: fakeWindows{nameErr: errors.New("the file has no version resource")}, want: vcNotTheRuntime},
		{name: "hold_fails", windows: fakeWindows{holdErr: errors.New("another program is writing the installer")}, want: vcFailed},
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

	vc, err := s.vcRuntimeOf("8.5")
	if err != nil {
		t.Fatalf("vcRuntimeOf(8.5) error = %v", err)
	}

	var announced []string

	got, err := s.installVCRuntime(t.Context(), vc, func(url, _ string) error {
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
// restart, and unless every file that phpv held and its folder are gone.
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

	for _, path := range w.held {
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

	vc, err := s.vcRuntimeOf("8.5")
	if err != nil {
		t.Fatalf("vcRuntimeOf(8.5) error = %v", err)
	}

	if got, err := s.installVCRuntime(t.Context(), vc, func(string, string) error { return nil }); !errors.Is(err, broken) {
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

	_, err := s.installVCRuntime(t.Context(), vcRuntimeResult{minor: "8.5"}, func(string, string) error { return closed })
	if !errors.Is(err, closed) || sent.Load() != 0 || len(w.runs) != 0 {
		t.Errorf("installVCRuntime with a failing announcement = %v, %d downloads, %d runs, want %v and nothing done",
			err, sent.Load(), len(w.runs), closed)
	}
}

// linkServer serves installerContent at /<name>/vc_redist.x64.exe for
// each name of good, answers 503 for any other name, and counts the
// requests of each path.
func linkServer(t *testing.T, good ...string) (base string, asked func(name string) int) {
	t.Helper()

	var mu sync.Mutex

	counts := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/vc_redist.x64.exe")

		mu.Lock()
		counts[name]++
		mu.Unlock()

		if !slices.Contains(good, name) {
			http.Error(w, "a link the test made fail", http.StatusServiceUnavailable)

			return
		}

		_, _ = w.Write([]byte(installerContent))
	}))
	t.Cleanup(server.Close)

	return server.URL, func(name string) int {
		mu.Lock()
		defer mu.Unlock()

		return counts[name]
	}
}

func TestInstallVCRuntime_TakesTheNextLinkWhenOneFails(t *testing.T) {
	t.Parallel()

	base, _ := linkServer(t, "second")
	first, second := base+"/first/vc_redist.x64.exe", base+"/second/vc_redist.x64.exe"
	w := &fakeWindows{needs: map[string]platform.LinkerVersion{"8.5": {Major: 14, Minor: 44}}}
	opts := w.options(first)
	opts.VCRuntimeURLs = []string{first, second}
	s := New(newFolder(t, nil), opts)

	vc, err := s.vcRuntimeOf("8.5")
	if err != nil {
		t.Fatalf("vcRuntimeOf(8.5) error = %v", err)
	}

	var announced [][2]string

	got, err := s.installVCRuntime(t.Context(), vc, func(url, failed string) error {
		announced = append(announced, [2]string{url, failed})

		return nil
	})
	if err != nil || got.Outcome != vcInstalled {
		t.Fatalf("installVCRuntime with its first link down = %+v, %v, want the outcome installed", got, err)
	}

	if want := [][2]string{{first, ""}, {second, first}}; !cmp.Equal(want, announced) {
		t.Errorf("installVCRuntime announced %q, want %q", announced, want)
	}

	assertInstallerRuns(t, w, 1)
}

func TestVCRedistURLs_GiveTheLinkOf2022OnlyToARuntimeItServes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		needed platform.LinkerVersion
		want   []string
	}{
		{needed: platform.LinkerVersion{Major: 14, Minor: 50}, want: []string{VCRedistURL, vcRedistVS18URL}},
		{needed: platform.LinkerVersion{Major: 14, Minor: 41}, want: []string{VCRedistURL, vcRedistVS18URL}},
		{needed: platform.LinkerVersion{Major: 14, Minor: 40}, want: []string{VCRedistURL, vcRedistVS18URL, vcRedistVS17URL}},
		{needed: platform.LinkerVersion{Major: 14, Minor: 16}, want: []string{VCRedistURL, vcRedistVS18URL, vcRedistVS17URL}},
	}

	for _, tc := range tests {
		if diff := cmp.Diff(tc.want, vcRedistURLs(tc.needed)); diff != "" {
			t.Errorf("vcRedistURLs(%s) (-want +got):\n%s", tc.needed, diff)
		}
	}
}

func TestInstallVCRuntime_AnInstallerThatIsRefusedEndsTheOffer(t *testing.T) {
	t.Parallel()

	base, asked := linkServer(t, "first", "second")
	w := &fakeWindows{unsigned: true}
	opts := w.options("")
	opts.VCRuntimeURLs = []string{base + "/first/vc_redist.x64.exe", base + "/second/vc_redist.x64.exe"}

	got, _ := installRuntimeOf85(t, New(newFolder(t, nil), opts))

	if got.Outcome != vcBadSignature || asked("second") != 0 || len(w.runs) != 0 {
		t.Errorf("installVCRuntime of a refused installer = %+v, %d requests of the second link, %d runs; want bad_signature and nothing more",
			got, asked("second"), len(w.runs))
	}
}

func TestInstallVCRuntime_EveryLinkDownFails(t *testing.T) {
	t.Parallel()

	base, asked := linkServer(t)
	w := &fakeWindows{}
	opts := w.options("")
	opts.VCRuntimeURLs = []string{base + "/first/vc_redist.x64.exe", base + "/second/vc_redist.x64.exe"}

	got, announced := installRuntimeOf85(t, New(newFolder(t, nil), opts))

	if got.Outcome != vcFailed || got.Enough || len(announced) != 2 || asked("second") == 0 || len(w.runs) != 0 {
		t.Errorf("installVCRuntime with every link down = %+v, announced %q; want failed after both links and no run", got, announced)
	}
}
