package phpini

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// interrupt leaves the version minor as an update that was killed does: only
// in its .prev- folder, which it returns.
func interrupt(t *testing.T, h home.Home, minor string) string {
	t.Helper()

	aside, err := h.SetAsidePrevious(minor)
	if err != nil {
		t.Fatalf("SetAsidePrevious(%q) error = %v", minor, err)
	}

	return aside.Path()
}

func TestWriting_ReachesAVersionThatAnInterruptedUpdateSetAside(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(t *testing.T, s *Service) error
		// want is a line that the php.ini of 8.5 holds afterwards, and ""
		// for a command that only has to leave a php.ini there.
		want string
	}{
		{name: "ini_set", want: "\nmemory_limit = 1G\n", run: func(t *testing.T, s *Service) error {
			t.Helper()
			_, err := s.SetDirective(t.Context(), DirectiveRequest{Directive: "memory_limit", Value: "1G"})

			return err
		}},
		{name: "ini_set_of_that_version", want: "\nmemory_limit = 1G\n", run: func(t *testing.T, s *Service) error {
			t.Helper()
			_, err := s.SetDirective(t.Context(), DirectiveRequest{Version: "8.5", Directive: "memory_limit", Value: "1G"})

			return err
		}},
		{name: "ini_unset", run: func(t *testing.T, s *Service) error {
			t.Helper()
			_, err := s.UnsetDirective(t.Context(), DirectiveRequest{Directive: "memory_limit"})

			return err
		}},
		{name: "ext_enable", want: "\nextension=php_gd.dll\n", run: func(t *testing.T, s *Service) error {
			t.Helper()
			_, err := s.SetExtensions(t.Context(), ExtensionRequest{Names: []string{"gd"}, State: ExtensionOn})

			return err
		}},
		{name: "ext_disable", run: func(t *testing.T, s *Service) error {
			t.Helper()
			_, err := s.SetExtensions(t.Context(), ExtensionRequest{Names: []string{"gd"}, State: ExtensionOff})

			return err
		}},
		{name: "ini_import", run: func(t *testing.T, s *Service) error {
			t.Helper()
			_, err := s.Import(t.Context(), ImportRequest{Version: "8.5"})

			return err
		}},
		{name: "ini_edit", want: "\nmemory_limit = 1G\n", run: func(t *testing.T, s *Service) error {
			t.Helper()
			fake := platformtest.NewFakeEditor(t, "[settings]\nmemory_limit = \"1G\"\n")
			_, err := s.WithEditor(waitingEditor(fake)).Edit(t.Context(), EditRequest{Dialogue: noUser()})

			return err
		}},
		{name: "sync", want: "\nextension=php_gd.dll\n", run: func(t *testing.T, s *Service) error {
			t.Helper()
			_, err := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}})

			return err
		}},
		{name: "recover", run: func(t *testing.T, s *Service) error {
			t.Helper()

			return s.Recover(t.Context())
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})
			interrupt(t, h, "8.5")

			if err := tc.run(t, s); err != nil {
				t.Fatalf("%s with 8.5 set aside error = %v", tc.name, err)
			}

			if text := string(readFile(t, iniPath(t, h, "8.5"))); !strings.Contains(text, tc.want) {
				t.Errorf("php.ini of 8.5 after %s = %q, want it to hold %q", tc.name, text, tc.want)
			}
		})
	}
}

func TestSyncExtensions_ADryRunPutsNothingBack(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	previous := interrupt(t, h, "8.5")

	if _, err := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}, DryRun: true}); err != nil {
		t.Fatalf("SyncExtensions(gd) dry run error = %v", err)
	}

	if _, err := os.Stat(previous); err != nil {
		t.Errorf("stat %s after a dry run = %v, want it where it was", previous, err)
	}

	if _, err := os.Stat(versionFolder(t, h, "8.5")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat the folder of 8.5 after a dry run = %v, want it still missing", err)
	}
}
