package phpini

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// holdingEditor is an Editor that saves text in the copy, and leaves behind a
// program that holds it.
type holdingEditor struct {
	tb   testing.TB
	text string
}

func (holdingEditor) Waits() bool { return true }

func (e holdingEditor) Open(_ context.Context, path string) error {
	// The folder outlives Edit, so the test removes it once the file is
	// free.
	e.tb.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(path)) })

	err := os.WriteFile(path, []byte(e.text), 0o600)
	platformtest.HoldOpen(e.tb, path)

	return err
}

func TestEdit_ACopyThatAProgramHoldsFailsNothingOnceItIsApplied(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := editOK(t, s, holdingEditor{tb: t, text: gdCopy}, "", noUser())
	if got.Outcome != EditApplied || !hasGD(t, h, "8.5") {
		t.Errorf("Edit() outcome = %q, gd in the php.ini of 8.5 is %t, want %q and true", got.Outcome, hasGD(t, h, "8.5"), EditApplied)
	}
}
