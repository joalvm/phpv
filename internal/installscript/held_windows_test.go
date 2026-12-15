package installscript

import (
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// holdNewFile is what a shell runs before the script to hold the new file
// as a virus scanner does: a handle that shares reads and writes but not
// deletes, which Windows refuses to rename, opened as soon as the file is
// written and kept until the shell ends, longer than any retry of the
// script. Move-Item is not touched: the moves of the script are the real
// ones, with the real delete of a move that overwrites.
const holdNewFile = `function Copy-Item { [CmdletBinding()] param([string]$LiteralPath, [string]$Destination); ` +
	`Microsoft.PowerShell.Management\Copy-Item -LiteralPath $LiteralPath -Destination $Destination; ` +
	`if ((Split-Path -Leaf $Destination) -like '.tmp-phpv.exe-*') { ` +
	`$global:Holding = [IO.File]::Open($Destination, 'Open', 'Read', 'Read') } }; `

// heldCase is a phpv.exe that the script replaces while a program holds the
// new file.
type heldCase struct {
	name string

	// running is whether a program runs the old phpv.exe.
	running bool
}

// check runs the script in sh, with the new file held, and fails the test
// unless the script fails and leaves the old phpv.exe where it was.
func (tc heldCase) check(t *testing.T, sh shell) {
	t.Helper()

	s := newScenario(t, sh, zipsOf(t, "amd64"))

	old := []byte(older)
	if tc.running {
		old = standIn(t)
	}

	s.installPhpv(t, old)

	if tc.running {
		keepRunning(t, s.phpv())
	}

	out, _ := s.command(t, holdNewFile+wrapperBody+`exit 0`)

	// The message is the one of the Windows of the machine.
	assertFailed(t, out)

	if strings.Contains(out, "could not be put back") {
		t.Errorf("the script says the old phpv.exe could not be put back:\n%s", out)
	}

	want := map[string]string{
		"bin/phpv.exe": string(old),
		"php.toml":     "memory_limit = '1G'\n",
	}
	if diff := cmp.Diff(want, withoutHeldFile(s.files(t))); diff != "" {
		t.Errorf("files of the phpv folder, but the held new file (-want +got):\n%s", diff)
	}
}

// withoutHeldFile returns files without the new file that the script wrote
// and could not remove, since a program held it.
func withoutHeldFile(files map[string]string) map[string]string {
	kept := make(map[string]string, len(files))

	for path, data := range files {
		if !strings.HasPrefix(path, "bin/.tmp-phpv.exe-") {
			kept[path] = data
		}
	}

	return kept
}

func TestInstall_AnOldFileThatARunningPhpvHoldsStopsTheScriptBeforeItMovesAnything(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, []byte(older))

		// The phpv.exe.old of an earlier update, which still runs.
		old := s.phpv() + ".old"
		if err := os.WriteFile(old, standIn(t), 0o700); err != nil {
			t.Fatalf("write %s: %v", old, err)
		}

		keepRunning(t, old)

		before := s.files(t)

		assertFailed(t, s.run(t), old, "still runs", "Close that phpv", "run this script again")

		if diff := cmp.Diff(before, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-before +after):\n%s", diff)
		}

		// The check comes after the downloads, so the release saw them.
		assertRequests(t, s.server, []string{
			selfupdatetest.LatestChecksumsPath, s.release.ChecksumsPath(), s.release.ZipPath("amd64"),
		})

		s.assertClean(t)
	})
}

func TestInstall_AnOldFileThatNoProgramHoldsIsRemovedAndTheScriptInstalls(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, []byte(older))

		old := s.phpv() + ".old"
		if err := os.WriteFile(old, standIn(t), 0o700); err != nil {
			t.Fatalf("write %s: %v", old, err)
		}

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

func TestInstall_ANewFileHeldLongerThanTheRetriesLeavesTheOldPhpvAsItWas(t *testing.T) {
	t.Parallel()

	tests := []heldCase{
		{name: "a_phpv_that_no_program_runs"},
		{name: "a_phpv_that_runs", running: true},
	}

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) { tc.check(t, sh) })
		}
	})
}
