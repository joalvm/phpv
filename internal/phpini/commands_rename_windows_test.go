package phpini

import (
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestCommands_AVersionThatKeptItsPHPIniSaysNotWrittenBeforeTheError(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"ext_enable": {"ext", "enable", "gd"},
		"ini_edit":   {"ini", "edit"},
		"ini_import": {"ini", "import"},
	}

	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertEnglish(t, func(t *testing.T) scene {
				t.Helper()

				h, s := newTestService(t)
				applyOK(t, s, memoryLimit(), ApplyOptions{})

				if name == "ini_import" {
					handEdit(t, h, "8.4", appendLines("display_errors = Off\n"))
				}

				// PHP at startup opens php.ini without delete sharing, and
				// Windows refuses to replace a file open that way.
				platformtest.HoldOpen(t, iniPath(t, h, "8.4"))

				s = s.WithEditor(waitingEditor(platformtest.NewFakeEditor(t, gdCopy))).WithClock(steppingClock())

				return scene{service: s, names: map[string]string{h.Root(): "<home>"}}
			}, args...)
		})
	}
}
