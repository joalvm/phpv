package project

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestPanel_ApplyPrintsWhatItTurnedOnAndReturnsTheHeldPHPIni(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, printed := m.panelIn(t, english(), dir)
	report := m.reading(t, dir)

	version, err := m.home.VersionPath("8.4")
	if err != nil {
		t.Fatalf("VersionPath(8.4) error = %v", err)
	}

	platformtest.HoldOpen(t, filepath.Join(version, "php.ini"))

	err = panel.Apply(t.Context(), report, []string{"intl"}, false)
	if _, ok := errors.AsType[*phpini.RenameError](err); !ok {
		t.Fatalf("Apply() error = %v, want a *phpini.RenameError", err)
	}

	if want := "gd: active in the global configuration."; !strings.Contains(consoletest.Collapsed(printed.String()), want) {
		t.Errorf("Apply() printed\n%s\nwant %q", printed, want)
	}
}
