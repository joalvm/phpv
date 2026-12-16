package phpini

import (
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// lateLine is what someone adds by hand to a php.ini while phpv works.
const lateLine = "; a note of mine\n"

// editsOnceChecked returns a clock that adds lateLine to the php.ini of 8.5
// in h once PHP checked the new one: a Service reads its clock before it
// starts a PHP and after, for each version, so that is the read number reads.
func editsOnceChecked(t *testing.T, h home.Home, reads int) func() time.Time {
	t.Helper()

	now := frozenClock()

	return func() time.Time {
		if reads--; reads == 0 {
			handEdit(t, h, "8.5", appendLines(lateLine))
		}

		return now()
	}
}

func TestService_KeepsWhatSomeoneWritesInAPHPIniWhilePHPChecksTheNewOne(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		setup func(t *testing.T, h home.Home, s *Service)
		// reads is how often the command reads the clock until PHP of 8.5
		// started.
		reads int
		run   func(t *testing.T, s *Service) error
	}{
		"a_change": {
			reads: 4,
			run: func(t *testing.T, s *Service) error {
				t.Helper()

				_, err := s.SetDirective(t.Context(), directive("", "memory_limit", "1G"))

				return err
			},
		},
		"an_import": {
			setup: func(t *testing.T, h home.Home, _ *Service) {
				t.Helper()

				handEdit(t, h, "8.5", appendLines("display_errors = Off\n"))
			},
			reads: 2,
			run: func(t *testing.T, s *Service) error {
				t.Helper()

				_, err := s.Import(t.Context(), ImportRequest{})

				return err
			},
		},
		"a_migration_of_another_version": {
			setup: func(t *testing.T, h home.Home, _ *Service) {
				t.Helper()

				// 8.5 is not migrated: it follows a layer that changed.
				powerShellIni(t, h, "8.4", "")
				putLayer(t, h.GlobalLayerPath(), "[settings]\nmemory_limit = \"1G\"\n")
			},
			reads: 4,
			run: func(t *testing.T, s *Service) error {
				t.Helper()

				_, err := s.Migrate(t.Context())

				return err
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})

			if tc.setup != nil {
				tc.setup(t, h, s)
			}

			want := maps.Clone(snapshot(t, h.Root()))
			want["versions/8.5/php.ini"] += lateLine

			err := tc.run(t, s.WithClock(editsOnceChecked(t, h, tc.reads)))

			wantErr := &EditedError{Files: []EditedFile{{Version: "8.5", Path: iniPath(t, h, "8.5")}}}
			if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, wantErr) {
				t.Errorf("error = %v, want %v", err, wantErr)
			}

			assertNothingWritten(t, h, want)
		})
	}
}
