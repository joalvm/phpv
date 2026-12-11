//go:build !windows

package platform

import (
	"errors"
	"slices"
	"testing"
)

func TestSplitCommandLine_SplitsAtSpaces(t *testing.T) {
	t.Parallel()

	got, err := splitCommandLine("  code --wait   -n ")
	if err != nil {
		t.Fatalf("splitCommandLine() error = %v", err)
	}

	if want := []string{"code", "--wait", "-n"}; !slices.Equal(got, want) {
		t.Errorf("splitCommandLine() = %q, want %q", got, want)
	}
}

func TestEditor_OpenWithoutEDITORHasNoDefaultEditor(t *testing.T) {
	t.Parallel()

	err := Editor{}.Open(t.Context(), "global.toml")

	if !errors.Is(err, ErrNoEditor) {
		t.Errorf("Editor{}.Open() error = %v, want ErrNoEditor", err)
	}
}

func TestDefaultEditorProgram_IsNoEditor(t *testing.T) {
	t.Parallel()

	if program, err := defaultEditorProgram(); !errors.Is(err, ErrNoEditor) || program != "" {
		t.Errorf("defaultEditorProgram() = %q, %v, want no program and ErrNoEditor", program, err)
	}
}
