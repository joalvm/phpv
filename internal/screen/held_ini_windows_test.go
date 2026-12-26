package screen

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestProject_AHeldPHPIniShowsWhatWasTurnedOnBeforeTheError(t *testing.T) {
	t.Parallel()

	for _, held := range [][]string{{"8.4"}, {"8.4", "8.5"}} {
		t.Run(strings.Join(held, "_"), func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, spanish, projectScene())
			d := driven(t, projectOpen(t, m, 80, 24), nil)

			for _, minor := range held {
				platformtest.HoldOpen(t, filepath.Join(phpinitest.VersionFolder(t, m.home, minor), "php.ini"))
			}

			d.press("enter")

			got := strings.Join(strings.Fields(text(d.afterProject())), " ")
			done, problem := strings.Index(got, "activas en la configuración global"), strings.Index(got, "ERROR")

			if done < 0 || problem < done || !strings.Contains(got, "no se pudo reemplazar") {
				t.Errorf("the screen after Enter with %v held:\n%s\nwant what was turned on before the error", held, got)
			}
		})
	}
}
