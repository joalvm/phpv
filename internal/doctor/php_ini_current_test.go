package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// refreshed makes the php.ini of the versions of f the one that the settings
// give, as a write of phpv does, and returns the paths of the two that
// TestPHPIniCurrent uses.
func refreshed(t *testing.T, f fixture) (string, string) {
	t.Helper()

	first := writeIni(t, f, "8.4", generatedIni("extension_dir = \"ext\"\n"))
	second := writeIni(t, f, "8.5", generatedIni("extension_dir = \"ext\"\n"))

	return first, second
}

func TestPHPIniCurrent_NamesTheVersionsWhosePHPIniIsLate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(t *testing.T, ini string)
		stale  bool
	}{
		{name: "every_php_ini_current", change: func(*testing.T, string) {}},
		{
			name: "a_deleted_php_ini",
			change: func(t *testing.T, ini string) {
				t.Helper()

				if err := os.Remove(ini); err != nil {
					t.Fatal(err)
				}
			},
			stale: true,
		},
		{
			name: "a_php_ini_without_a_setting",
			change: func(t *testing.T, ini string) {
				t.Helper()

				if err := os.WriteFile(ini, []byte(generatedIni("")), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			stale: true,
		},
		{
			name: "a_php_ini_edited_by_hand",
			change: func(t *testing.T, ini string) {
				t.Helper()

				if err := os.WriteFile(ini, []byte(generatedIni("")+"memory_limit = 2G\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			_, ini := refreshed(t, f)
			tc.change(t, ini)

			want := Result{ID: "php_ini_current", Status: StatusOK, Message: say("php_ini_current_ok")}
			if tc.stale {
				want = Result{
					ID: "php_ini_current", Status: StatusProblem,
					Message: say("php_ini_current", console.List{"8.5"}), Hint: say("php_ini_current_hint"),
					Items: []string{filepath.Join(f.home.VersionsDir(), "8.5", "php.ini")},
				}
			}

			if diff := cmp.Diff(want, f.service().phpIniCurrent(), ignoringTheScreen()); diff != "" {
				t.Errorf("phpIniCurrent() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPHPIniCurrent_ReadsTheSettingsThatPhpvGives(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	refreshed(t, f)

	stale, err := phpini.New(f.home).Stale([]string{"8.4", "8.5"})
	if err != nil || len(stale) > 0 {
		t.Fatalf("Stale() of the php.ini files of the fixture = %v, %v; want none", stale, err)
	}
}
