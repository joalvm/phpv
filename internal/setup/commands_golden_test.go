package setup

import (
	"bytes"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// printed returns what phpv setup prints for result in look l: its stdout,
// then, after a line that says so, its stderr when it printed something.
func printed(t *testing.T, l consoletest.Look, result Result) string {
	t.Helper()

	translator, err := i18n.New(l.Lang)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{
		Stdout: &stdout, Stderr: &stderr, Stdin: strings.NewReader(""), Translator: translator,
		Color: l.Color, StderrColor: l.Color,
	})

	if err := (commands{texts: translator, out: out}).print(result); err != nil {
		t.Fatalf("print(%+v) error = %v", result, err)
	}

	if stderr.Len() == 0 {
		return stdout.String()
	}

	return stdout.String() + "--- stderr ---\n" + stderr.String()
}

// freshRun is a run that set everything: the user PATH, PHPV_HOME and the
// launcher of Composer.
func freshRun() Result {
	return Result{
		Path:     PathResult{Added: []string{`D:\php\bin`, `D:\php\current`}, Removed: []string{}},
		PhpvHome: HomeResult{Value: `D:\php`, Saved: true},
		Launcher: LauncherResult{Path: `D:\php\bin\composer.exe`, Copied: true},
		OtherPHP: []string{},
	}
}

// emptyMigration is the migration of a run that found a PowerShell phpv and
// has nothing else to say.
func emptyMigration() *Migration {
	return &Migration{
		Versions: []phpini.ImportedVersion{}, Global: []phpini.ChangedName{}, Deleted: []string{}, OldFiles: []string{},
	}
}

func TestPrint_ShowsEachStepWhatTheMigrationDidAndWhatNeedsAttention(t *testing.T) {
	t.Parallel()

	backup84 := `D:\php\versions\8.4\php.ini.phpv-bak`
	backup85 := `D:\php\versions\8.5\php.ini.phpv-bak`
	script := `C:\Users\ana\phpv`

	migration := emptyMigration()
	migration.Versions = []phpini.ImportedVersion{
		{
			Version: "8.4", Imported: []phpini.ChangedName{}, Backup: &backup84, Written: true,
			LeftOut: []phpini.LeftOut{
				{Name: "extension_dir", Reason: phpini.LeftOutReserved},
				{Name: "auto_prepend_file", Reason: phpini.LeftOutRemoved},
				{Name: `C:\php\ext\php_x.dll`, Reason: phpini.LeftOutPath},
				{Name: "memory_limit", Reason: phpini.LeftOutSection},
				{Name: "sendmail_path", Reason: phpini.LeftOutValue},
			},
		},
		{
			Version: "8.5", Imported: []phpini.ChangedName{}, Backup: &backup85, Written: true,
			LeftOut: []phpini.LeftOut{
				{Name: "session.cookie_samesite", Reason: phpini.LeftOutQuoted},
				{Name: "my ext", Reason: phpini.LeftOutName},
				{Name: "xdebug", Reason: phpini.LeftOutDLLMissing},
			},
		},
	}
	migration.Global = []phpini.ChangedName{{Name: "gd"}, {Name: "memory_limit"}}
	migration.Deleted = []string{`D:\php\composer\composer.bat`, `D:\php\composer\composer`}
	migration.OldScript = &script

	result := freshRun()
	result.Launcher.Copied = false
	result.Path.Removed = []string{`C:\Users\ana\phpv\bin`, `%PHPV_HOME%\composer`}
	result.Migration = migration
	result.OtherPHP = []string{`C:\xampp\php\php.exe`, `C:\tools\php\php.exe`}

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, l consoletest.Look) string {
		t.Helper()

		return printed(t, l, result)
	})
}

func TestPrint_English(t *testing.T) {
	t.Parallel()

	nothing := freshRun()
	nothing.Path.Added = []string{}
	nothing.PhpvHome.Saved = false
	nothing.Launcher.Copied = false

	onlyTheOldCommand := nothing
	onlyTheOldCommand.Path.Removed = []string{`C:\Users\ana\phpv\bin`}

	noHome := freshRun()
	noHome.PhpvHome.Saved = false

	sharedFolder := freshRun()
	sharedFolder.Migration = emptyMigration()
	sharedFolder.Migration.OldFiles = []string{`D:\php\phpv.ps1`, `D:\php\bin\phpv.cmd`}

	noComposer := freshRun()
	noComposer.Launcher = LauncherResult{Path: `D:\php\bin\composer.exe`, Skipped: true}

	tests := map[string]Result{
		"every_step":                     freshRun(),
		"without_composer":               noComposer,
		"nothing_to_do":                  nothing,
		"a_user_path_without_phpv_home":  noHome,
		"only_the_old_command_leaves":    onlyTheOldCommand,
		"the_old_script_shares_a_folder": sharedFolder,
	}

	for name, result := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			consoletest.EachLook(t, consoletest.Looks()[:1], func(t *testing.T, l consoletest.Look) string {
				t.Helper()

				return printed(t, l, result)
			})
		})
	}
}

func TestPrint_PrintsItsDocumentAloneWithJSON(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{Stdout: &stdout, Stderr: &stderr, Translator: translator, JSON: true})

	result := freshRun()
	result.OtherPHP = []string{`C:\xampp\php\php.exe`}

	if err := (commands{texts: translator, out: out}).print(result); err != nil {
		t.Fatalf("print() error = %v", err)
	}

	if text := stdout.String(); !strings.HasPrefix(text, "{") || strings.Contains(text, "INFO") || stderr.Len() != 0 {
		t.Errorf("print() with --json = stdout %q, stderr %q, want the document alone", text, stderr.String())
	}
}
