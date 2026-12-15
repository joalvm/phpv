package doctor

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

func TestRun_APHPThatNeverEndsIsTheErrorOfEveryCheckThatStartsItAndNoOther(t *testing.T) {
	t.Parallel()

	const wait = 300 * time.Millisecond

	f := newFixture(t)
	f.options.PHPWait = wait
	phpexectest.Hang(t, projectFake(t, f, []string{"redis"}))

	report := f.service().Run(t.Context())
	wantErr := phpexec.TimeoutError{Exe: filepath.Join(f.home.CurrentPath(), "php.exe"), Wait: wait}

	for _, id := range []string{"php_ini_read", "project_extensions"} {
		got := result(t, report, id)

		timeout, ok := errors.AsType[*phpexec.TimeoutError](got.Err)
		if !ok || got.Status != StatusProblem {
			t.Errorf("%s with a PHP that never ends = status %v, error %v, want a problem with a *phpexec.TimeoutError", id, got.Status, got.Err)

			continue
		}

		if diff := cmp.Diff(wantErr, *timeout); diff != "" {
			t.Errorf("the timeout of %s (-want +got):\n%s", id, diff)
		}
	}

	if got := result(t, report, "php_ini_edited"); got.Err != nil {
		t.Errorf("php_ini_edited, which starts no PHP, = %+v, want it to run", got)
	}
}
