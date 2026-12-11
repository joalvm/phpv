package setup

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// commandRun is one run of phpv setup.
type commandRun struct {
	stdout string
	stderr string
	code   int
}

// runCommand runs phpv setup the way app runs it: under the phpv root
// command, with the console in the mode that --json chooses, stdin no
// terminal, and every error reported through ErrorTable. app adds the table
// of composer after it, which maps the launcher that Windows keeps in use.
func runCommand(t *testing.T, lang i18n.Lang, service func() (*Service, error), args ...string) commandRun {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{
		Stdout:     &stdout,
		Stderr:     &stderr,
		Stdin:      strings.NewReader(""),
		Translator: translator,
		JSON:       slices.Contains(args, "--json"),
		Verbose:    slices.Contains(args, "--verbose"),
	})

	root := &cobra.Command{Use: "phpv", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("verbose", false, "")
	root.AddCommand(Commands(translator, out, service)...)
	root.SetOut(&stdout)
	root.SetArgs(args)

	code := out.Report(root.Execute(), ErrorTable())

	return commandRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func TestCommands_AnArgumentIsABadUsage(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("must not build the service") }

	got := runCommand(t, i18n.English, service, "setup", "now")
	if got.code != 2 || got.stdout != "" || !strings.HasPrefix(got.stderr, "phpv: ") {
		t.Errorf("phpv setup now = %+v, want exit 2, nothing on stdout and a message on stderr", got)
	}
}

func TestCommands_AServiceThatCannotBeBuiltIsAnUnexpectedError(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("no phpv folder") }

	got := runCommand(t, i18n.English, service, "setup", "--json")
	if got.code != 1 || got.stderr != "" || !strings.Contains(got.stdout, `"code": "unexpected"`) {
		t.Errorf("phpv setup --json without a phpv folder = %+v, want exit 1 and the error unexpected", got)
	}
}

func TestCommands_AServiceWithoutWhatTheProgramGivesIsAnUnexpectedError(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	service := func() (*Service, error) { return f.service(), nil }

	got := runCommand(t, i18n.English, service, "setup", "--json")
	if got.code != 1 || got.stderr != "" || !strings.Contains(got.stdout, `"code": "unexpected"`) {
		t.Errorf("phpv setup --json without the user environment = %+v, want exit 1 and the error unexpected", got)
	}
}
