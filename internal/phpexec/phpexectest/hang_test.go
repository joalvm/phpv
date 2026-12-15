package phpexectest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestHang_MakesOneFakePHPKeepRunningWhereAnotherAnswers(t *testing.T) {
	t.Parallel()

	fake := Build(t)
	plain, hanging := t.TempDir(), t.TempDir()

	for _, folder := range []string{plain, hanging} {
		if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
			t.Fatalf("link the fake PHP into %s: %v", folder, err)
		}
	}

	Hang(t, hanging)

	if err := exec.CommandContext(t.Context(), filepath.Join(plain, filepath.Base(fake)), "-n", "-m").Run(); err != nil {
		t.Errorf("php -n -m of a fake with no Hang = %v, want it to answer", err)
	}

	// The fake holds on for far longer than the wait of the test, so only
	// the end of the context stops it.
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	err := exec.CommandContext(ctx, filepath.Join(hanging, filepath.Base(fake)), "-n", "-m").Run()
	if _, exited := errors.AsType[*exec.ExitError](err); !exited || ctx.Err() == nil {
		t.Errorf("php -n -m after Hang = %v, context error %v; want a fake that runs until the context kills it", err, ctx.Err())
	}
}
