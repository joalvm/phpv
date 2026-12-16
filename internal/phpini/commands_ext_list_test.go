package phpini

import (
	"bytes"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// runPaintedCommand runs a command like runCommand, with a console whose
// color is on.
func runPaintedCommand(t *testing.T, s *Service, args ...string) commandRun {
	t.Helper()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{Stdout: &stdout, Stderr: &stderr, Translator: translator, Color: true})

	root := &cobra.Command{Use: "phpv", SilenceErrors: true, SilenceUsage: true}
	root.AddCommand(Commands(translator, out, func() (*Service, error) { return s, nil }, func() (string, error) { return "", nil })...)
	root.SetArgs(args)
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	code := out.Report(root.Execute(), ErrorTable())

	return commandRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// listService returns a service whose global layer turns gd on and whose
// layer of 8.5 turns it off, and the opcache that only 8.4 has stays as it
// is.
func listService(t *testing.T) *Service {
	t.Helper()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\ngd = true\n")
	writeLayerFile(t, h, "8.5", "[extensions]\ngd = false\n")

	return s
}

func TestExtCommands_ListPrintsTheTableInBothLanguages(t *testing.T) {
	t.Parallel()

	s := listService(t)

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english",
			lang: "en",
			want: "extension  global  8.4  8.5\n" +
				"gd         on      ·    off\n" +
				"opcache    ·       ·    missing\n" +
				"xdebug     ·       ·    ·\n",
		},
		{
			name: "spanish",
			lang: "es",
			want: "extensión  global    8.4  8.5\n" +
				"gd         activada  ·    desactivada\n" +
				"opcache    ·         ·    falta\n" +
				"xdebug     ·         ·    ·\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, tc.lang, s, "ext", "list")
			if diff := cmp.Diff(ran(tc.want, ""), got, cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv ext list (-want +got):\n%s", diff)
			}
		})
	}
}

func TestExtCommands_ListShowsWhatALayerSaysUnlessItTurnsOnWhatTheVersionLacks(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	// 8.5 has no DLL of opcache, and no version has one of legacy or
	// nothing. A layer that turns an extension off says off even then; a
	// layer that turns on what is not there, as when a DLL goes after the
	// layer was written, and a layer that says nothing, read missing.
	writeLayerFile(t, h, "8.5", "[extensions]\nopcache = false\nlegacy = false\nnothing = true\n")

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english",
			lang: "en",
			want: "extension  global  8.4      8.5\n" +
				"gd         ·       ·        ·\n" +
				"legacy     ·       missing  off\n" +
				"nothing    ·       missing  missing\n" +
				"opcache    ·       ·        off\n" +
				"xdebug     ·       ·        ·\n",
		},
		{
			name: "spanish",
			lang: "es",
			want: "extensión  global  8.4    8.5\n" +
				"gd         ·       ·      ·\n" +
				"legacy     ·       falta  desactivada\n" +
				"nothing    ·       falta  falta\n" +
				"opcache    ·       ·      desactivada\n" +
				"xdebug     ·       ·      ·\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, tc.lang, s, "ext", "list")
			if diff := cmp.Diff(ran(tc.want, ""), got, cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv ext list (-want +got):\n%s", diff)
			}
		})
	}

	// The document keeps saying what each layer says and what each version
	// does with it: the version has no DLL whatever the layer says.
	matrix, err := s.ExtensionMatrix("8.5")
	if err != nil {
		t.Fatal(err)
	}

	got := map[string][2]string{}
	for _, row := range matrix.Extensions {
		got[row.Name] = [2]string{string(row.Layers["8.5"]), string(row.Effective["8.5"])}
	}

	want := map[string][2]string{
		"gd":      {"inherit", "off"},
		"legacy":  {"off", "missing"},
		"nothing": {"on", "missing"},
		"opcache": {"off", "missing"},
		"xdebug":  {"inherit", "off"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ExtensionMatrix(8.5) layers and effective states (-want +got):\n%s", diff)
	}
}

func TestExtCommands_ListPrintsTheVersionOfPHPAlone(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listService(t), "ext", "list", "--php", "8.4")

	want := ran("extension  global  8.4\ngd         on      ·\nopcache    ·       ·\nxdebug     ·       ·\n", "")
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(commandRun{})); diff != "" {
		t.Errorf("phpv ext list --php 8.4 (-want +got):\n%s", diff)
	}
}

func TestExtCommands_ListPaintsEachToneWhenColorIsOn(t *testing.T) {
	t.Parallel()

	got := runPaintedCommand(t, listService(t), "ext", "list")

	want := "\x1b[1mextension\x1b[0m  \x1b[1mglobal\x1b[0m  \x1b[1m8.4\x1b[0m  \x1b[1m8.5\x1b[0m\n" +
		"gd         \x1b[32mon\x1b[0m      \x1b[90m·\x1b[0m    \x1b[91moff\x1b[0m\n" +
		"opcache    \x1b[90m·\x1b[0m       \x1b[90m·\x1b[0m    \x1b[33mmissing\x1b[0m\n" +
		"xdebug     \x1b[90m·\x1b[0m       \x1b[90m·\x1b[0m    \x1b[90m·\x1b[0m\n"

	if got.stdout != want || got.stderr != "" || got.code != 0 {
		t.Errorf("phpv ext list with color = %+v, want stdout %q", got, want)
	}
}

func TestExtCommands_ListPrintsTheMatrixAsTheDocument(t *testing.T) {
	t.Parallel()

	s := listService(t)

	got := runCommand(t, "en", s, "ext", "list", "--json", "--php", "8.5")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ext list --json --php 8.5 = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	for _, want := range []string{`"versions": [`, `"name": "gd"`, `"global": "on"`, `"8.5": "off"`, `"name": "xdebug"`} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("phpv ext list --json --php 8.5 = %q, want it to hold %q", got.stdout, want)
		}
	}

	if strings.Contains(got.stdout, "8.4") {
		t.Errorf("phpv ext list --json --php 8.5 = %q, want no column of 8.4", got.stdout)
	}
}

// The exit code of a --php that is no minor version belongs to the error
// table of versions, which phpini cannot import: the tests of app cover
// it.
func TestExtCommands_ListReportsItsUsageAndItsErrors(t *testing.T) {
	t.Parallel()

	s := listService(t)

	tests := []struct {
		name string
		args []string
		exit int
		text string
	}{
		{name: "an_argument", args: []string{"ext", "list", "gd"}, exit: 2, text: "phpv ext list"},
		{name: "not_installed", args: []string{"ext", "list", "--php", "8.3"}, exit: 1, text: "PHP 8.3 is not installed"},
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
