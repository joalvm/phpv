package matrix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
)

// TestApply_WithNoPHPInstalledSaysThatTheLayerHoldsTheChange checks the
// line of an apply that wrote a layer and had no php.ini to regenerate: it
// says the change was applied, and not that there was nothing to apply.
func TestApply_WithNoPHPInstalledSaysThatTheLayerHoldsTheChange(t *testing.T) {
	t.Parallel()

	h := phpinitest.NewHome(t)
	m := loadedFrom(t, options(t, phpini.New(h), i18n.English))

	key, change := memoryLimitIn(globalLayer, "1G")
	m.pending[key] = change

	_, notes := playAndSettle(t, m, "ctrl+s")

	printed := said(t, i18n.English, notes)
	if !strings.Contains(printed, "Applied to the layers. No php.ini was regenerated") || strings.Contains(printed, "Nothing") {
		t.Errorf("the notice of an apply that wrote the global layer with no PHP installed:\n%s", printed)
	}

	if text, err := os.ReadFile(h.GlobalLayerPath()); err != nil || !strings.Contains(string(text), `memory_limit = "1G"`) {
		t.Errorf("the global layer = %q, %v, want memory_limit = \"1G\" in it", text, err)
	}
}

// TestApply_WithNothingPendingOverAHandEditedPHPIniClaimsNoMatch checks the
// line of an apply that leaves a php.ini edited by hand as it is, which
// is not a match of the layers, and says so.
func TestApply_WithNothingPendingOverAHandEditedPHPIniClaimsNoMatch(t *testing.T) {
	t.Parallel()

	h, m := handEdited(t)
	clear(m.pending)

	_, notes := playAndSettle(t, m, "ctrl+s")

	printed := said(t, i18n.English, notes)
	for _, want := range []string{"Nothing regenerated", "A php.ini edited by hand stays as it is"} {
		if !strings.Contains(printed, want) {
			t.Errorf("the notice over a hand-edited php.ini lacks %q:\n%s", want, printed)
		}
	}

	if strings.Contains(printed, "already matches") || strings.Contains(printed, "Nothing to apply") {
		t.Errorf("the notice over a hand-edited php.ini claims it matches the layers:\n%s", printed)
	}

	ini := filepath.Join(phpinitest.VersionFolder(t, h, "8.5"), "php.ini")
	if text, err := os.ReadFile(ini); err != nil || !strings.Contains(string(text), "; mine") {
		t.Errorf("the php.ini of 8.5 = %q, %v, want the hand edit kept", text, err)
	}
}
