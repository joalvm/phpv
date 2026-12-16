package platformtest

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
)

func TestMain(m *testing.M) {
	RunIfFakeEditor()
	os.Exit(m.Run())
}

// openWith opens file in the fake editor through the real Editor of
// platform, which splits its command as EDITOR is split.
func openWith(ctx context.Context, editor FakeEditor, file string) error {
	return platform.Editor{Command: editor.Command()}.Open(ctx, file)
}

func writeFile(t *testing.T, content string) string {
	t.Helper()

	file := filepath.Join(t.TempDir(), "8.4.toml")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", file, err)
	}

	return file
}

func TestFakeEditor_WritesItsRoundsAndKeepsWhatItSaw(t *testing.T) {
	t.Parallel()

	editor := NewFakeEditor(t, "[extensions]\ngd = true\n", Keep, "last\n")
	file := writeFile(t, "start\n")

	wants := []struct{ saw, after string }{
		{saw: "start\n", after: "[extensions]\ngd = true\n"},
		{saw: "[extensions]\ngd = true\n", after: "[extensions]\ngd = true\n"},
		{saw: "[extensions]\ngd = true\n", after: "last\n"},
		{saw: "last\n", after: "last\n"},
	}

	for i, want := range wants {
		if err := openWith(t.Context(), editor, file); err != nil {
			t.Fatalf("run %d error = %v", i+1, err)
		}

		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}

		if string(got) != want.after || editor.Saw(t, i+1) != want.saw || editor.Opened(t, i+1) != file {
			t.Errorf("run %d: saw %q, left %q, opened %q, want %q, %q, %q",
				i+1, editor.Saw(t, i+1), got, editor.Opened(t, i+1), want.saw, want.after, file)
		}
	}

	if editor.Runs() != len(wants) {
		t.Errorf("Runs() = %d, want %d", editor.Runs(), len(wants))
	}
}

func TestFakeEditor_RemovesTheCopiesThatPhpvKeptWhenTheTestEnds(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	kept := filepath.Join(dir, keptCopyPrefix+"1", "global.toml")
	other := filepath.Join(dir, "layers", "global.toml")

	t.Run("a_test_that_edits", func(t *testing.T) {
		editor := NewFakeEditor(t, "first\n", "second\n")

		for _, file := range []string{kept, other} {
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(file, nil, 0o600); err != nil {
				t.Fatal(err)
			}

			if err := openWith(t.Context(), editor, file); err != nil {
				t.Fatalf("open %s: %v", file, err)
			}
		}
	})

	if _, err := os.Stat(filepath.Dir(kept)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the copy after the test: %v, want it removed", err)
	}

	if _, err := os.Stat(other); err != nil {
		t.Errorf("a file that is no copy of phpv after the test: %v, want it as it was", err)
	}
}

func TestFakeEditor_RunsNothingUntilItIsOpened(t *testing.T) {
	t.Parallel()

	if runs := NewFakeEditor(t, "x").Runs(); runs != 0 {
		t.Errorf("Runs() of an editor that never ran = %d, want 0", runs)
	}
}

func TestFakeEditor_HoldWaitsForReleaseAfterItReadTheFile(t *testing.T) {
	t.Parallel()

	editor := NewFakeEditor(t, "after\n")
	editor.Hold(t)

	file := writeFile(t, "before\n")
	done := make(chan error, 1)

	go func() { done <- openWith(t.Context(), editor, file) }()

	editor.WaitStarted(t, 1)

	if got, _ := os.ReadFile(file); string(got) != "before\n" {
		t.Errorf("the held editor changed the file to %q before it was released", got)
	}

	editor.Release(t)

	if err := <-done; err != nil {
		t.Fatalf("the released editor error = %v", err)
	}

	if got, _ := os.ReadFile(file); string(got) != "after\n" {
		t.Errorf("the released editor left %q, want %q", got, "after\n")
	}
}

func TestFakeEditor_FailsOnAFileItCannotRead(t *testing.T) {
	t.Parallel()

	editor := NewFakeEditor(t)

	if err := openWith(t.Context(), editor, filepath.Join(t.TempDir(), "missing.toml")); err == nil {
		t.Errorf("the fake editor on a missing file error = nil, want an exit with an error")
	}
}
