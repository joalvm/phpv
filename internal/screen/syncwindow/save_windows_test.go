package syncwindow

import (
	"os"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestModel_SaysWhyAPHPIniCannotBeReplaced(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		block func(t *testing.T, path string)
	}{
		{"held_by_another_program", func(t *testing.T, path string) {
			t.Helper()
			t.Cleanup(platformtest.HoldOpen(t, path))
		}},
		{"read_only", func(t *testing.T, path string) {
			t.Helper()

			if err := os.Chmod(path, 0o400); err != nil {
				t.Fatalf("make %s read-only: %v", path, err)
			}

			t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := shop(t, "gd", "intl").build(t)
			m := openSite(t, s, plain())
			tt.block(t, versionFile(t, s, "php.ini"))

			got := saved(t, driven(t, m), "ERROR", "ctrl+s")

			if got.last == nil {
				t.Errorf("last error = nil, with the window showing:\n%s", shown(got))
			}
		})
	}
}
