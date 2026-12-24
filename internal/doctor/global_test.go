package doctor

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

func TestGlobalCommand_IsTheFirstBatOfTheGlobalPackagesByName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{name: "empty_folder"},
		{name: "one", files: []string{"laravel", "laravel.bat"}, want: "laravel"},
		{name: "three", files: []string{"pint.bat", "laravel.bat", "Envoy.BAT"}, want: "Envoy"},
		{name: "no_bat", files: []string{"laravel", "laravel.php"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			writeFiles(t, f.home.ComposerBinDir(), tc.files...)

			if got := f.service().globalCommand(); got != tc.want {
				t.Errorf("globalCommand() over %q = %q, want %q", tc.files, got, tc.want)
			}
		})
	}

	t.Run("no_folder", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t)
		writeFiles(t, filepath.Dir(f.home.ComposerBinDir()), "autoload.php")

		if got := f.service().globalCommand(); got != "" {
			t.Errorf("globalCommand() without vendor\\bin = %q, want none", got)
		}
	})
}

// globalReport is otherPHPReport on a machine with global commands.
func globalReport() Report {
	report := otherPHPReport()
	report.Checks[0] = report.Checks[0].adding(say("php_in_path_other_global", "laravel"))

	return report
}

func TestDocument_SaysThatTheOtherPHPRunsTheGlobalCommandsToo(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	got := document(globalReport(), wording{texts: translator}).Checks[0].Message
	want := `Another PHP runs before the one of phpv: C:\xampp\php\php.exe. ` +
		"That PHP also runs the global commands of Composer, like laravel"

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("message of php_in_path with global commands (-want +got):\n%s", diff)
	}
}

func TestPrint_SaysThatTheOtherPHPRunsTheGlobalCommandsToo(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, l consoletest.Look) string {
		t.Helper()

		return printed(t, l, globalReport())
	})
}

func TestPrint_ShowsTheGlobalCommandsThatTheTerminalDoesNotFind(t *testing.T) {
	t.Parallel()

	report := soundReport()
	report.Checks[1] = globalNotFound(folderOf+`\composer\vendor\bin`, "laravel", say("composer_in_path_global_setup"))

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, l consoletest.Look) string {
		t.Helper()

		return printed(t, l, report)
	})
}
