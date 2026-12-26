package console

import (
	"strings"
	"testing"
)

// helpRun prints h on a console with opts and returns what it wrote.
func helpRun(t *testing.T, opts Options, h Help) string {
	t.Helper()

	c, stdout, _ := blocksConsole(opts)
	if err := c.Help(h); err != nil {
		t.Fatalf("Help() error = %v", err)
	}

	return stdout.String()
}

func sampleHelp() Help {
	return Help{
		Head: []HelpSpan{{Text: "phpv", Tone: ToneStrong}, {Text: " "}, {Text: "0.3.0", Tone: ToneGood}, {Text: "   Install PHP on Windows"}},
		Sections: []HelpSection{
			{Title: "Usage", Rows: []HelpRow{{Name: "phpv [command]"}}},
			{Title: "Versions", Rows: []HelpRow{{Name: "list", About: "Lists the versions"}, {Name: "self-update", About: "Updates phpv"}}},
			{Title: "Flags", Rows: []HelpRow{{Name: "-h, --help", About: "Shows the help"}, {Name: "    --json", About: "Prints JSON"}}},
			{Title: "Empty"},
		},
		Foot: "More about a command: `phpv list --help`",
	}
}

func TestHelp_LaysOutTheHeadTheSectionsAndTheFoot(t *testing.T) {
	t.Parallel()

	// The names of every section share one column, as wide as the widest name
	// that has a text: the line of usage does not widen it, and a section with
	// no row has no title.
	want := `
  phpv 0.3.0   Install PHP on Windows

  Usage
    phpv [command]

  Versions
    list          Lists the versions
    self-update   Updates phpv

  Flags
    -h, --help    Shows the help
        --json    Prints JSON

  More about a command: phpv list --help
`

	if got := helpRun(t, Options{}, sampleHelp()); got != want {
		t.Errorf("Help() = %q, want %q", got, want)
	}
}

func TestHelp_PaintsTheHeadTitlesNamesAndCommands(t *testing.T) {
	t.Parallel()

	got := helpRun(t, Options{Color: true}, sampleHelp())

	for _, want := range []string{
		"  \x1b[1mphpv\x1b[0m \x1b[32m0.3.0\x1b[0m   Install PHP on Windows\n",
		"  \x1b[1mVersions\x1b[0m\n",
		"    \x1b[1mlist\x1b[0m          Lists the versions\n",
		"        \x1b[1m--json\x1b[0m    Prints JSON\n",
		"    phpv [command]\n",
		"  \x1b[90mMore about a command: \x1b[0m\x1b[36mphpv list --help\x1b[0m\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Help() with color has no %q, in\n%q", want, got)
		}
	}
}

func TestHelp_AlignsTheRowsOfASectionWithNoTitleAndPaintsTheCommandsOfTheLead(t *testing.T) {
	t.Parallel()

	h := Help{
		Lead: "Run it:\n  phpv list | more",
		Sections: []HelpSection{
			{Rows: []HelpRow{{Name: "phpv", About: "Opens phpv"}}},
			{Title: "Versions", Rows: []HelpRow{{Name: "self-update", About: "Updates phpv"}}},
		},
	}

	want := `
  Run it:
    phpv list | more

  phpv            Opens phpv

  Versions
    self-update   Updates phpv
`

	if got := helpRun(t, Options{}, h); got != want {
		t.Errorf("Help() = %q, want %q", got, want)
	}

	if got, command := helpRun(t, Options{Color: true}, h), "    \x1b[36mphpv list | more\x1b[0m\n"; !strings.Contains(got, command) {
		t.Errorf("Help() with color has no %q, in\n%q", command, got)
	}
}

func TestHelp_WrapsATextUnderItselfAndKeepsACommandWhole(t *testing.T) {
	t.Parallel()

	command := "  phpv completion fish > ~/.config/fish/completions/phpv.fish && echo a-very-long-command-that-does-not-fit"

	h := Help{
		Lead: "Prints the script of a shell.\n\nfish, in your profile:\n" + command,
		Sections: []HelpSection{{Title: "Flags", Rows: []HelpRow{
			{Name: "--verbose", About: "Shows the full chain of an error, the whole of it, with every step that led to the error that ended the command"},
		}}},
	}

	want := "\n  Prints the script of a shell.\n\n  fish, in your profile:\n  " + command + `

  Flags
    --verbose   Shows the full chain of an error, the whole of it, with every
                step that led to the error that ended the command
`

	if got := helpRun(t, Options{}, h); got != want {
		t.Errorf("Help() = %q, want %q", got, want)
	}
}

func TestHelp_PrintsWhateverTheMode(t *testing.T) {
	t.Parallel()

	if got := helpRun(t, Options{JSON: true}, sampleHelp()); !strings.HasPrefix(got, "\n  phpv 0.3.0   ") {
		t.Errorf("Help() with --json = %q, want the help", got)
	}
}

func TestHelp_ReturnsAFailedWrite(t *testing.T) {
	t.Parallel()

	c := New(Options{Stdout: failingWriter{}, Translator: english()})

	if err := c.Help(sampleHelp()); err == nil {
		t.Error("Help() on a failing stdout error = nil, want an error")
	}
}

func TestTally_IsABadgeInTheColorsOfErrorThatSaysNothingAfterIt(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.problems"] = "%d PROBLEMS"

	tests := []struct {
		name  string
		color bool
		want  string
	}{
		{name: "without_color", want: "\n  2 PROBLEMS\n"},
		{name: "with_color", color: true, want: "\n  \x1b[1;97;41m 2 PROBLEMS \x1b[0m\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, _ := blocksConsole(Options{Translator: texts, Color: tc.color})
			if err := c.Tally("fake.problems", 2); err != nil {
				t.Fatalf("Tally() error = %v", err)
			}

			if stdout.String() != tc.want {
				t.Errorf("Tally() = %q, want %q", stdout.String(), tc.want)
			}
		})
	}
}
