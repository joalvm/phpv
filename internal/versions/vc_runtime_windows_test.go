package versions

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// attack is what another program does to the installer between the check
// of its signature and its run: write another file over it, rename it,
// delete it, and rename its folder. It returns what Windows answered to
// each, nil for a change that went through.
func attack(path string) []error {
	return []error{
		os.WriteFile(path, []byte("another program"), 0o600),
		os.Rename(path, path+".old"),
		os.Remove(path),
		os.Rename(filepath.Dir(path), filepath.Dir(path)+".old"),
	}
}

// assertAllBusy fails unless Windows refused every change of attack.
func assertAllBusy(t *testing.T, when string, errs []error) {
	t.Helper()

	if len(errs) == 0 {
		t.Errorf("no program attacked the installer %s, so the test proves nothing", when)
	}

	for _, err := range errs {
		if !platform.IsBusy(err) {
			t.Errorf("a change of the installer %s = %v, want Windows to refuse it as busy", when, err)
		}
	}
}

func TestInstallVCRuntime_NoProgramChangesTheInstallerBetweenTheCheckAndTheRun(t *testing.T) {
	t.Parallel()

	url, _ := installerServer(t)
	w := &fakeWindows{}
	opts := w.options(url)
	opts.HoldFile = platform.HoldFile

	var atCheck, atName, atRun []error

	var ranContent string

	opts.VerifySignature = func(path, signer string) error {
		atCheck = attack(path)

		return w.verifySignature(path, signer)
	}
	opts.OriginalFilename = func(path string) (string, error) {
		atName = attack(path)

		return w.originalFilename(path)
	}
	opts.RunElevated = func(path string, args []string) (int, error) {
		atRun = attack(path)

		content, err := os.ReadFile(path)
		if err != nil {
			return 0, err
		}

		ranContent = string(content)

		return w.runElevated(path, args)
	}

	got, _ := installRuntimeOf85(t, New(newFolder(t, nil), opts))

	assertAllBusy(t, "while its signature was checked", atCheck)
	assertAllBusy(t, "while its name was read", atName)
	assertAllBusy(t, "while it ran", atRun)

	if got.Outcome != vcInstalled || ranContent != installerContent {
		t.Errorf("installVCRuntime = %+v, which ran %q; want the outcome installed, from the file that was checked", got, ranContent)
	}

	assertInstallerRuns(t, w, 1)
}

// The attack above is real: with no hold, the same changes go through, so
// the test above fails when phpv holds nothing, or lets go too early.
func TestInstallVCRuntime_WithoutTheHoldAnotherProgramChangesTheInstaller(t *testing.T) {
	t.Parallel()

	url, _ := installerServer(t)
	w := &fakeWindows{}
	opts := w.options(url)
	opts.HoldFile = func(string) (io.Closer, error) { return io.NopCloser(nil), nil }

	var written error

	opts.VerifySignature = func(path, _ string) error {
		written = os.WriteFile(path, []byte("another program"), 0o600)

		return errors.New("a test that only attacks")
	}

	got, _ := installRuntimeOf85(t, New(newFolder(t, nil), opts))

	if written != nil || got.Outcome != vcBadSignature {
		t.Errorf("a write over the installer with no hold = %v, outcome %q, want it to go through", written, got.Outcome)
	}
}

func TestInstallVCRuntime_AnInstallerThatStaysHeldFailsNothing(t *testing.T) {
	t.Parallel()

	url, _ := installerServer(t)
	w := &fakeWindows{}
	opts := w.options(url)

	release := func() {}

	// Windows Installer, or an antivirus, holds the file after its run.
	opts.RunElevated = func(path string, args []string) (int, error) {
		release = platformtest.HoldOpen(t, path)

		return w.runElevated(path, args)
	}

	got, _ := installRuntimeOf85(t, New(newFolder(t, nil), opts))
	if got.Outcome != vcInstalled || !got.Enough || !platform.IsBusy(got.kept) {
		t.Errorf("installVCRuntime with its file held = %+v, want the outcome installed, and why the file stays", got)
	}

	release()

	if err := os.RemoveAll(filepath.Dir(w.held[0])); err != nil {
		t.Errorf("remove the folder of the installer once nothing holds it: %v", err)
	}
}
