package platform

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSplitCommandLine_ReadsQuotesAsWindowsDoes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
		want []string
	}{
		{name: "one_program", line: "notepad", want: []string{"notepad"}},
		{name: "arguments", line: "code --wait -n", want: []string{"code", "--wait", "-n"}},
		{name: "quoted_path_with_spaces", line: `"C:\Program Files\Editor\ed.exe" --new "two words"`, want: []string{`C:\Program Files\Editor\ed.exe`, "--new", "two words"}},
		{name: "unquoted_backslashes", line: `C:\tools\ed.exe /x`, want: []string{`C:\tools\ed.exe`, "/x"}},
		{name: "nothing", line: "", want: []string{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := splitCommandLine(tc.line)
			if err != nil {
				t.Fatalf("splitCommandLine(%q) error = %v", tc.line, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("splitCommandLine(%q) (-want +got):\n%s", tc.line, diff)
			}
		})
	}
}

func TestSplitCommandLine_RefusesALineWithANullCharacter(t *testing.T) {
	t.Parallel()

	if got, err := splitCommandLine("code\x00 --wait"); err == nil {
		t.Errorf("splitCommandLine(a NUL) = %q, want an error", got)
	}
}

func TestEditor_OpenReportsACommandThatSplitsWrong(t *testing.T) {
	t.Parallel()

	err := Editor{Command: "code\x00"}.Open(t.Context(), "global.toml")

	if failure, ok := errors.AsType[*EditorError](err); !ok || failure.Program != "code\x00" {
		t.Errorf("Open() with a NUL in EDITOR error = %v, want an *EditorError for the whole command", err)
	}
}

func TestEditor_OpenRunsAProgramWhosePathHasSpaces(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "my editor")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}

	program := filepath.Join(dir, "ed.exe")
	copyFile(t, testBinary(t), program)

	out := filepath.Join(dir, "recorded file.txt")
	file := filepath.Join(dir, "8.4.toml")

	editor := Editor{Command: helperCommand(t, program, "record", out, "-n", "two words")}

	if err := editor.Open(t.Context(), file); err != nil {
		t.Fatalf("Open(%q) with the program %q error = %v", file, program, err)
	}

	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read what the program recorded: %v", err)
	}

	want := "-n\ntwo words\n" + file
	if diff := cmp.Diff(want, string(got)); diff != "" {
		t.Errorf("the arguments of the program (-want +got):\n%s", diff)
	}
}

func TestDefaultEditorProgram_IsNotepadInTheSystemFolder(t *testing.T) {
	t.Parallel()

	got, err := defaultEditorProgram()
	if err != nil {
		t.Fatalf("defaultEditorProgram() error = %v", err)
	}

	system, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	if want := filepath.Join(system, "notepad.exe"); !strings.EqualFold(got, want) {
		t.Errorf("defaultEditorProgram() = %q, want %q", got, want)
	}

	if _, err := os.Stat(got); err != nil {
		t.Errorf("defaultEditorProgram() = %q, which does not exist: %v", got, err)
	}
}

// copyFile copies the file at from to a new file at to.
func copyFile(t *testing.T, from, to string) {
	t.Helper()

	source, err := os.Open(from)
	if err != nil {
		t.Fatalf("open %s: %v", from, err)
	}

	defer func() { _ = source.Close() }()

	target, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o700)
	if err != nil {
		t.Fatalf("create %s: %v", to, err)
	}

	if _, err := io.Copy(target, source); err != nil {
		t.Fatalf("copy %s to %s: %v", from, to, err)
	}

	if err := target.Close(); err != nil {
		t.Fatalf("close %s: %v", to, err)
	}
}
