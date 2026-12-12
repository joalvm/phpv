package screen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// TestApply_WithNoPHPInstalledSaysThatTheLayerHoldsTheChange checks the
// line of an apply that wrote a layer and had no php.ini to regenerate: it
// says the change was applied, and not that there was nothing to apply.
func TestApply_WithNoPHPInstalledSaysThatTheLayerHoldsTheChange(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testWait, BusyWait: testBusyWait})
	m := loadedFrom(t, options(t, phpini.New(h), i18n.English))

	key, change := memoryLimitIn(globalLayer, "1G")
	m.pending[key] = change

	m = playAndSettle(t, m, "ctrl+s")

	frame := strings.Join(strings.Fields(m.View().Content), " ")
	if !strings.Contains(frame, "Applied to the layers. No php.ini was regenerated") || strings.Contains(frame, "Nothing") {
		t.Errorf("the footer of an apply that wrote the global layer with no PHP installed:\n%s", frame)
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

	m = playAndSettle(t, m, "ctrl+s")

	frame := strings.Join(strings.Fields(m.View().Content), " ")
	for _, want := range []string{"Nothing regenerated", "A php.ini edited by hand stays as it is"} {
		if !strings.Contains(frame, want) {
			t.Errorf("the footer over a hand-edited php.ini lacks %q:\n%s", want, frame)
		}
	}

	if strings.Contains(frame, "already matches") || strings.Contains(frame, "Nothing to apply") {
		t.Errorf("the footer over a hand-edited php.ini claims it matches the layers:\n%s", frame)
	}

	ini := filepath.Join(versionFolder(t, h, "8.5"), "php.ini")
	if text, err := os.ReadFile(ini); err != nil || !strings.Contains(string(text), "; mine") {
		t.Errorf("the php.ini of 8.5 = %q, %v, want the hand edit kept", text, err)
	}
}
