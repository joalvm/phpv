package phpexec

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// testWait is the wait of a test that stops a PHP: far shorter than the
// minute that the stand-in hangs for, long enough for it to start.
const testWait = 250 * time.Millisecond

func TestPHP_WaitStopsAPHPThatNeverEnds(t *testing.T) {
	t.Parallel()

	runs := []struct {
		name string
		run  func(php PHP) error
	}{
		{name: "modules", run: func(php PHP) error { _, err := php.Modules(t.Context(), ""); return err }},
		{name: "settings", run: func(php PHP) error { _, err := php.Settings(t.Context(), ""); return err }},
		{name: "script", run: func(php PHP) error { _, err := php.Script(t.Context(), "", "script.php", "arg"); return err }},
		{name: "check_startup", run: func(php PHP) error { return php.CheckStartup(t.Context(), "") }},
		{name: "loaded_ini", run: func(php PHP) error { _, err := php.LoadedIni(t.Context()); return err }},
		{name: "loaded_modules", run: func(php PHP) error { _, err := php.LoadedModules(t.Context()); return err }},
	}

	for _, tc := range runs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			php := standIn(t, "hang").WithWait(testWait)

			start := time.Now()
			err := tc.run(php)

			timeout, ok := errors.AsType[*TimeoutError](err)
			if !ok {
				t.Fatalf("%s of a PHP that never ends = %v, want a *TimeoutError", tc.name, err)
			}

			if diff := cmp.Diff(TimeoutError{Exe: php.exe, Wait: testWait}, *timeout); diff != "" {
				t.Errorf("%s of a PHP that never ends (-want +got):\n%s", tc.name, diff)
			}

			// A run returns only when its process has ended, so a PHP that
			// phpv had not stopped would keep it for the whole minute.
			if elapsed := time.Since(start); elapsed > 30*time.Second {
				t.Errorf("%s of a PHP that never ends took %s, want it stopped after %s", tc.name, elapsed, testWait)
			}
		})
	}
}

func TestPHP_ContextOfTheCallerEndsBeforeTheWait(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ends func(parent context.Context) (context.Context, context.CancelFunc)
		want error
	}{
		{
			name: "canceled",
			ends: func(parent context.Context) (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(parent)
				timer := time.AfterFunc(100*time.Millisecond, cancel)

				return ctx, func() {
					timer.Stop()
					cancel()
				}
			},
			want: context.Canceled,
		},
		{
			name: "deadline",
			ends: func(parent context.Context) (context.Context, context.CancelFunc) {
				return context.WithTimeout(parent, 100*time.Millisecond)
			},
			want: context.DeadlineExceeded,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := tc.ends(t.Context())
			defer cancel()

			err := standIn(t, "hang").WithWait(time.Minute).CheckStartup(ctx, "")

			if _, isTimeout := errors.AsType[*TimeoutError](err); isTimeout || !errors.Is(err, tc.want) {
				t.Errorf("CheckStartup of a PHP that hangs, whose caller ended with %v = %v, want that error and no *TimeoutError", tc.want, err)
			}
		})
	}
}

func TestPHP_AttachIsNotBoundByTheWait(t *testing.T) {
	t.Parallel()

	// The stand-in outlives the wait by far, and ends with 3 on its own.
	code, err := standIn(t, "slow").WithWait(20*time.Millisecond).Attach(t.Context(), nil, Streams{})
	if err != nil || code != 3 {
		t.Errorf("Attach of a PHP that outlives the wait = exit %d, %v; want exit 3 and no error: the Composer launcher has no bound", code, err)
	}
}

func TestPHP_WaitDefaultsWhenZero(t *testing.T) {
	t.Parallel()

	exe := filepath.Join(t.TempDir(), "php.exe")

	tests := []struct {
		name string
		php  PHP
		want time.Duration
	}{
		{name: "new", php: New(exe), want: DefaultWait},
		{name: "zero", php: New(exe).WithWait(0), want: DefaultWait},
		{name: "environment", php: NewWithEnviron(exe, nil).WithWait(0), want: DefaultWait},
		{name: "given", php: New(exe).WithWait(time.Second), want: time.Second},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.php.bound(); got != tc.want {
				t.Errorf("the wait of %s = %s, want %s", tc.name, got, tc.want)
			}
		})
	}

	if DefaultWait != 30*time.Second {
		t.Errorf("DefaultWait = %s, want the 30 seconds of the spec", DefaultWait)
	}
}
