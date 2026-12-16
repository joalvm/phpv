package download

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileFrom_AnInterruptionEndsTheDownloadAndLeavesNothing(t *testing.T) {
	t.Parallel()

	var interrupt context.CancelFunc

	opts := fast()
	opts.ProgressEvery = -1
	opts.Interruptible = func(ctx context.Context) (context.Context, context.CancelFunc) {
		held, cancel := context.WithCancel(ctx)
		interrupt = cancel

		return held, cancel
	}

	// The user presses Ctrl-C when the last byte is there, so the body is
	// whole and must not be saved.
	opts.Progress = func(p Progress) {
		if p.Received == int64(len("a build")) {
			interrupt()
		}
	}

	first, _ := serve(t, text(t, "a build"))
	mirror, mirrorRequests := serve(t, text(t, "a build"))
	dest := filepath.Join(t.TempDir(), "php.zip")

	_, err := New(opts).FileFrom(t.Context(), []string{first.URL, mirror.URL}, dest, "", recorder(new([]try)))
	if !errors.Is(err, ErrInterrupted) {
		t.Errorf("FileFrom() error = %v, want ErrInterrupted", err)
	}

	if n := mirrorRequests.Load(); n != 0 {
		t.Errorf("FileFrom() sent %d requests to the second source after the interruption, want none", n)
	}

	if left, err := os.ReadDir(filepath.Dir(dest)); err != nil || len(left) != 0 {
		t.Errorf("the folder of the download has %v, error %v, want it empty", left, err)
	}
}

func TestFile_GivesTheInterruptionBackWhenItEnds(t *testing.T) {
	t.Parallel()

	held := 0
	opts := fast()
	opts.Interruptible = func(ctx context.Context) (context.Context, context.CancelFunc) {
		held++

		return ctx, func() { held-- }
	}

	server, _ := serve(t, text(t, "a build"))

	if err := New(opts).File(t.Context(), server.URL, filepath.Join(t.TempDir(), "php.zip"), ""); err != nil || held != 0 {
		t.Errorf("File() error = %v with %d interruptions held, want none of both", err, held)
	}
}
