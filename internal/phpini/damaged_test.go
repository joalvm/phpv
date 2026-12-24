package phpini

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// damage takes the php.exe out of the version minor of h.
func damage(t *testing.T, h home.Home, minor string) {
	t.Helper()

	if err := os.Remove(filepath.Join(versionFolder(t, h, minor), "php.exe")); err != nil {
		t.Fatal(err)
	}
}

func TestWriting_OfTheGlobalLayerNamesEachDamagedVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(t *testing.T, s *Service) (Writing, error)
	}{
		{name: "ini_set", run: func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			return s.SetDirective(t.Context(), DirectiveRequest{Directive: "memory_limit", Value: "1G"})
		}},
		{name: "ini_unset_of_nothing", run: func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			return s.UnsetDirective(t.Context(), DirectiveRequest{Directive: "memory_limit"})
		}},
		{name: "ext_enable", run: func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			return s.SetExtensions(t.Context(), ExtensionRequest{Names: []string{"gd"}, State: ExtensionOn})
		}},
		{name: "ini_edit", run: func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			return editUnchanged(t, s)
		}},
		{name: "sync", run: func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			result, err := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}})

			return result.Writing, err
		}},
	}

	want := []Notice{{Code: NoticeVersionDamaged, Version: "8.4"}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			damage(t, h, "8.4")

			got, err := tc.run(t, s)
			if err != nil {
				t.Fatalf("%s with 8.4 damaged error = %v", tc.name, err)
			}

			if diff := cmp.Diff(want, got.Notices); diff != "" {
				t.Errorf("notices of %s (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}

// editUnchanged runs ini edit of the global layer and saves the copy as it
// was.
func editUnchanged(t *testing.T, s *Service) (Writing, error) {
	t.Helper()

	result, err := s.WithEditor(waitingEditor(platformtest.NewFakeEditor(t, platformtest.Keep))).Edit(t.Context(), EditRequest{Dialogue: noUser()})

	return result.Writing, err
}

func TestTarget_ADamagedVersionIsNotJustMissing(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	damage(t, h, "8.4")

	_, err := s.SetDirective(t.Context(), DirectiveRequest{Version: "8.4", Directive: "memory_limit", Value: "1G"})
	if damaged, ok := errors.AsType[*home.DamagedError](err); !ok || damaged.Minor != "8.4" {
		t.Errorf("SetDirective(8.4) of a damaged version error = %v, want a *home.DamagedError of 8.4", err)
	}
}
