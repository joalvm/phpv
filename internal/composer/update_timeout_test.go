package composer

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

func TestUpdate_APHPThatNeverEndsStopsTheUpdateAndKeepsComposerPhar(t *testing.T) {
	t.Parallel()

	const wait = 250 * time.Millisecond

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")
	phpexectest.Hang(t, h.CurrentPath())

	before := writeScriptPhar(t, h, versionLines("2.10.0")...)

	_, err := newService(h, server.URL).WithPHPWait(wait).Update(t.Context(), (&announced{}).call)

	want := phpexec.TimeoutError{Exe: filepath.Join(h.CurrentPath(), phpName), Wait: wait}

	timeout, ok := errors.AsType[*phpexec.TimeoutError](err)
	if !ok {
		t.Fatalf("Update() with a PHP that never ends = %v, want a *phpexec.TimeoutError: no old version to guess from", err)
	}

	if diff := cmp.Diff(want, *timeout); diff != "" {
		t.Errorf("Update() with a PHP that never ends (-want +got):\n%s", diff)
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: the version was never read", requests)
	}

	assertOnlyThePhar(t, h, before)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("take the lock after an update that timed out: %v, want it free", err)
	}

	if err := holder.Release(); err != nil {
		t.Error(err)
	}
}
