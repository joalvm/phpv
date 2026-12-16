package platform

import (
	"errors"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// skipUnlessElevated skips a test that runs a program as administrator
// from a process that is not elevated: Windows would show the UAC prompt
// and wait for someone to answer it. CI runs its tests elevated, where no
// prompt appears.
func skipUnlessElevated(t *testing.T) {
	t.Helper()

	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("runs only elevated, where running as administrator shows no UAC prompt")
	}
}

func TestRunElevated_ReturnsTheExitCodeOfTheProgram(t *testing.T) {
	t.Parallel()
	skipUnlessElevated(t)

	dir, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	cmd := filepath.Join(dir, "cmd.exe")

	for _, code := range []int{0, 1, 1638, 3010} {
		args := []string{"/d", "/c", "exit", strconv.Itoa(code)}

		if got, err := RunElevated(cmd, args); err != nil || got != code {
			t.Errorf("RunElevated(%q, %q) = %d, %v, want %d", cmd, args, got, err, code)
		}
	}
}

func TestRunElevated_MissingProgramIsAnError(t *testing.T) {
	t.Parallel()
	skipUnlessElevated(t)

	path := filepath.Join(t.TempDir(), "vc_redist.x64.exe")

	if got, err := RunElevated(path, nil); err == nil {
		t.Errorf("RunElevated(%q) = %d, nil, want an error", path, got)
	}
}

func TestRunElevated_RefusesANulByteInThePathOrInAnArgumentAndRunsNothing(t *testing.T) {
	t.Parallel()
	skipUnlessElevated(t)

	dir, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	cmd := filepath.Join(dir, "cmd.exe")

	tests := []struct {
		name string
		path string
		args []string
	}{
		{name: "path", path: cmd + nulSuffix, args: []string{"/d", "/c", "exit", "3"}},
		{name: "argument", path: cmd, args: []string{"/d", "/c", "exit", "3" + nulSuffix}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// A call that cut the text at the NUL would run cmd.exe, which
			// exits with 3.
			got, err := RunElevated(tc.path, tc.args)
			if !errors.Is(err, syscall.EINVAL) || got != 0 {
				t.Errorf("RunElevated(%q, %q) = %d, %v, want 0 and an error that matches EINVAL", tc.path, tc.args, got, err)
			}
		})
	}
}
