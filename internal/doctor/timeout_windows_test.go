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

func TestRun_APHPThatNeverEndsIsTheErrorOfTheCheckThatStartsItAndNoOther(t *testing.T) {
	t.Parallel()

	const wait = 300 * time.Millisecond

	f := newFixture(t)
	f.options.PHPWait = wait
	phpexectest.Hang(t, f.activateFake(t, "8.5"))

	report := f.service().Run(t.Context())
	wantErr := phpexec.TimeoutError{Exe: filepath.Join(f.home.CurrentPath(), "php.exe"), Wait: wait}

	got := result(t, report, "php_ini_read")

	timeout, ok := errors.AsType[*phpexec.TimeoutError](got.Err)
	if !ok || got.Status != StatusProblem {
		t.Fatalf("php_ini_read with a PHP that never ends = status %v, error %v, want a problem with a *phpexec.TimeoutError", got.Status, got.Err)
	}

	if diff := cmp.Diff(wantErr, *timeout); diff != "" {
		t.Errorf("the timeout of php_ini_read (-want +got):\n%s", diff)
	}

	if got := result(t, report, "php_ini_edited"); got.Err != nil {
		t.Errorf("php_ini_edited, which starts no PHP, = %+v, want it to run", got)
	}
}
