package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsTerminal_FilesAndPipesAreNoTerminal(t *testing.T) {
	t.Parallel()

	file, err := os.Create(filepath.Join(t.TempDir(), "answers.txt"))
	if err != nil {
		t.Fatalf("create a file: %v", err)
	}

	t.Cleanup(func() { _ = file.Close() })

	closed, err := os.Create(filepath.Join(t.TempDir(), "closed.txt"))
	if err != nil {
		t.Fatalf("create a file: %v", err)
	}

	if err := closed.Close(); err != nil {
		t.Fatalf("close %s: %v", closed.Name(), err)
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}

	t.Cleanup(func() { _, _ = reader.Close(), writer.Close() })

	tests := []struct {
		name string
		file *os.File
	}{
		{name: "regular_file", file: file},
		{name: "closed_file", file: closed},
		{name: "pipe_reader", file: reader},
		{name: "pipe_writer", file: writer},
		{name: "nil", file: nil},
	}

	for _, tc := range tests {
		if IsTerminal(tc.file) {
			t.Errorf("IsTerminal(%s) = true, want false", tc.name)
		}
	}
}
