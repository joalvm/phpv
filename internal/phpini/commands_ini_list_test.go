package phpini

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// listedSettings returns a service whose global layer sets error_log, to a
// path with a letter beyond ASCII, memory_limit and nosuch.directive, which
// no PHP knows, and whose layer of 8.5 sets error_log to the empty value.
// Version 8.5 is the active one.
func listedSettings(t *testing.T) *Service {
	t.Helper()

	h, s := newTestService(t)
	setOK(t, s, directive("", "error_log", `C:\José\php.log`))
	setOK(t, s, directive("", "memory_limit", "512M"))
	setOK(t, s, directive("", "nosuch.directive", "1"))
	setOK(t, s, directive("8.5", "error_log", ""))
	activate(t, h, "8.5")

	return s
}

func TestIniCommands_ListPrintsTheMatrixInBothLanguages(t *testing.T) {
	t.Parallel()

	s := listedSettings(t)

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english",
			lang: "en",
			want: "directive         global           8.4  8.5  effective 8.5\n" +
				"error_log         C:\\José\\php.log  ·    \"\"   \"\"\n" +
				"memory_limit      512M             ·    ·    512M\n" +
				"nosuch.directive  1                ·    ·    ·\n",
		},
		{
			name: "spanish",
			lang: "es",
			want: "directiva         global           8.4  8.5  efectivo 8.5\n" +
				"error_log         C:\\José\\php.log  ·    \"\"   \"\"\n" +
				"memory_limit      512M             ·    ·    512M\n" +
				"nosuch.directive  1                ·    ·    ·\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, tc.lang, s, "ini", "list", "--changed")
			if diff := cmp.Diff(ran(tc.want, ""), got, cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv ini list --changed (-want +got):\n%s", diff)
			}
		})
	}
}

func TestIniCommands_ListWithoutChangedAddsTheDirectivesThatPHPKnows(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listedSettings(t), "ini", "list")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ini list = %+v, want exit 0 and nothing on stderr", got)
	}

	rows := map[string][]string{}

	for _, line := range strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			rows[fields[0]] = fields[1:]
		}
	}

	want := map[string][]string{
		"upload_max_filesize": {"·", "·", "·", "2M"},
		"nosuch.directive":    {"1", "·", "·", "·"},
		"memory_limit":        {"512M", "·", "·", "512M"},
	}

	for name, cells := range want {
		if diff := cmp.Diff(cells, rows[name]); diff != "" {
			t.Errorf("phpv ini list, the cells of %s (-want +got):\n%s", name, diff)
		}
	}

	if len(rows) < 20 {
		t.Errorf("phpv ini list printed %d rows, want the header and a row for each directive that PHP knows", len(rows))
	}
}

func TestIniCommands_ListKeepsTheDirectivesThatHoldTheTextInAnyCase(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listedSettings(t), "ini", "list", "MEMORY")

	want := ran("directive     global  8.4  8.5  effective 8.5\nmemory_limit  512M    ·    ·    512M\n", "")
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(commandRun{})); diff != "" {
		t.Errorf("phpv ini list MEMORY (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ListWithPHPKeepsThatVersionAndItsEffectiveColumn(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listedSettings(t), "ini", "list", "--changed", "--php", "8.4")

	want := ran("directive         global           8.4  effective 8.4\n"+
		"error_log         C:\\José\\php.log  ·    C:\\José\\php.log\n"+
		"memory_limit      512M             ·    512M\n"+
		"nosuch.directive  1                ·    ·\n", "")
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(commandRun{})); diff != "" {
		t.Errorf("phpv ini list --changed --php 8.4 (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ListWithNoActiveVersionHasNoEffectiveColumn(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	setOK(t, s, directive("", "memory_limit", "512M"))

	got := runCommand(t, "en", s, "ini", "list", "--changed")

	want := ran("directive     global  8.4  8.5\nmemory_limit  512M    ·    ·\n", "")
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(commandRun{})); diff != "" {
		t.Errorf("phpv ini list --changed with no active version (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ListWithNoVersionInstalledPrintsTheHeaderAlone(t *testing.T) {
	t.Parallel()

	s := New(home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait}))

	for lang, want := range map[i18n.Lang]string{"en": "directive  global\n", "es": "directiva  global\n"} {
		if got := runCommand(t, lang, s, "ini", "list"); got != ran(want, "") {
			t.Errorf("phpv ini list with no version installed in %s = %+v, want %q", lang, got, want)
		}
	}
}

func TestIniCommands_ListPaintsTheHeaderStrongAndWhatIsNotThereFaint(t *testing.T) {
	t.Parallel()

	got := runPaintedCommand(t, listedSettings(t), "ini", "list", "--changed", "MEMORY")

	want := "\x1b[1mdirective\x1b[0m     \x1b[1mglobal\x1b[0m  \x1b[1m8.4\x1b[0m  \x1b[1m8.5\x1b[0m  \x1b[1meffective 8.5\x1b[0m\n" +
		"memory_limit  512M    \x1b[90m·\x1b[0m    \x1b[90m·\x1b[0m    512M\n"

	if got.stdout != want || got.stderr != "" || got.code != 0 {
		t.Errorf("phpv ini list --changed MEMORY with color = %+v, want stdout %q", got, want)
	}
}

func TestIniCommands_ListPrintsTheMatrixAsTheDocument(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listedSettings(t), "ini", "list", "--changed", "--json", "MEMORY")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ini list --json = %+v, want exit 0 and nothing on stderr", got)
	}

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("phpv ini list --json printed %q: %v", got.stdout, err)
	}

	want := map[string]any{
		"versions":          []any{"8.4", "8.5"},
		"effective_version": "8.5",
		"settings": []any{map[string]any{
			"directive": "memory_limit",
			"global":    "512M",
			"layers":    map[string]any{"8.4": nil, "8.5": nil},
			"effective": "512M",
		}},
	}

	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("phpv ini list --json (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ListReportsItsUsageAndItsErrors(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	breakPHP(t, h, "8.5")

	tests := []struct {
		name string
		args []string
		exit int
		text string
	}{
		{name: "two_arguments", args: []string{"ini", "list", "a", "b"}, exit: 2, text: `The number of arguments of "phpv ini list" must be at most 1.`},
		{name: "not_installed", args: []string{"ini", "list", "--php", "8.3"}, exit: 1, text: "PHP 8.3 is not installed."},
		{name: "php_failed", args: []string{"ini", "list", "--changed"}, exit: 1, text: "PHP 8.5 did not run to read its modules and settings."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, "en", s, tc.args...)
			if got.code != tc.exit || got.stdout != "" || !strings.Contains(got.stderr, tc.text) {
				t.Errorf("phpv %v = exit %d, stdout %q, stderr %q, want exit %d and %q on stderr", tc.args, got.code, got.stdout, got.stderr, tc.exit, tc.text)
			}
		})
	}
}

func TestIniCommands_ListIsInTheHelpOfIni(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	group := runCommand(t, "en", s, "ini", "--help")
	if !strings.Contains(group.stdout, "Print the matrix of settings") {
		t.Errorf("phpv ini --help = %q, want it to list ini list", group.stdout)
	}

	command := runCommand(t, "es", s, "ini", "list", "--help")
	for _, want := range []string{"--changed", "Solo las directivas que fija una capa", "phpv ini list [text]"} {
		if !strings.Contains(command.stdout, want) {
			t.Errorf("phpv ini list --help = %q, want it to hold %q", command.stdout, want)
		}
	}
}
