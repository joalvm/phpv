package phpini

import (
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestExtEnable_AVersionThatKeptItsPHPIniSaysNotWrittenBeforeTheError(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		h, s := newTestService(t)
		applyOK(t, s, memoryLimit(), ApplyOptions{})

		// PHP at startup opens php.ini without delete sharing, and Windows
		// refuses to replace a file open that way.
		platformtest.HoldOpen(t, iniPath(t, h, "8.4"))

		return scene{service: s.WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
	}, "ext", "enable", "gd")
}
