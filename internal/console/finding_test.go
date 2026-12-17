package console

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func findingTexts() fakeTranslator {
	texts := english()
	texts["fake.title"] = "The terminal finds another PHP first"
	texts["fake.found"] = "It is at %s, so `phpv use` has no effect."
	texts["fake.fix"] = "Remove %s from the system PATH, or uninstall that PHP."
	texts["fake.reset"] = "Run `icacls \"%s\" /reset`"
	texts["fake.close"] = "Close it"
	texts["fake.ended"] = "Then open it again."
	texts["fake.inherit"] = "Then run `icacls \"%s\" /inheritance:r /grant:r \"*S-1-5-18:(OI)(CI)F\"`"

	return texts
}

func TestFinding_PrintsTheTitleWhatWasFoundAndEachStepOfTheFix(t *testing.T) {
	t.Parallel()

	finding := Finding{
		Title: Text{Key: "fake.title"},
		Found: Text{Key: "fake.found", Args: []any{`C:\xampp\php\php.exe`}},
		Fix:   []Text{{Key: "fake.fix", Args: []any{`C:\xampp\php`}}},
	}

	tests := []struct {
		name  string
		color bool
		want  string
	}{
		{
			name: "without_color",
			want: "\n  The terminal finds another PHP first\n" +
				"  It is at C:\\xampp\\php\\php.exe, so phpv use has no effect.\n" +
				"  → Remove C:\\xampp\\php from the system PATH, or uninstall that PHP.\n",
		},
		{
			name:  "with_color",
			color: true,
			want: "\n  \x1b[1mThe terminal finds another PHP first\x1b[0m\n" +
				"  It is at C:\\xampp\\php\\php.exe, so \x1b[36mphpv use\x1b[0m has no effect.\n" +
				"  \x1b[36m→\x1b[0m Remove C:\\xampp\\php from the system PATH, or uninstall that PHP.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, _ := blocksConsole(Options{Translator: findingTexts(), Color: tc.color})
			if err := c.Finding(finding); err != nil {
				t.Fatalf("Finding() error = %v", err)
			}

			if stdout.String() != tc.want {
				t.Errorf("Finding() = %q, want %q", stdout.String(), tc.want)
			}
		})
	}
}

func TestFinding_GivesEachStepOfTheFixALineOfItsOwnAndEndsItWithAPeriod(t *testing.T) {
	t.Parallel()

	finding := Finding{
		Title: Text{Key: "fake.title"},
		Found: Text{Key: "fake.found", Args: []any{"C:/a"}},
		Fix: []Text{
			{Key: "fake.reset", Args: []any{`C:\Users\someone\AppData\Local\phpv`}},
			{Key: "fake.inherit", Args: []any{`C:\Users\someone\AppData\Local\phpv`}},
		},
	}

	c, stdout, _ := blocksConsole(Options{Translator: findingTexts()})
	if err := c.Finding(finding); err != nil {
		t.Fatalf("Finding() error = %v", err)
	}

	want := "\n  The terminal finds another PHP first\n" +
		"  It is at C:/a, so phpv use has no effect.\n" +
		"  → Run icacls \"C:\\Users\\someone\\AppData\\Local\\phpv\" /reset.\n" +
		"  → Then run\n" +
		"    icacls \"C:\\Users\\someone\\AppData\\Local\\phpv\" /inheritance:r /grant:r \"*S-1-5-18:(OI)(CI)F\".\n"

	if got := stdout.String(); got != want {
		t.Errorf("Finding() = %q, want %q", got, want)
	}
}

func TestWay_PutsTheStepsOnOneLineAfterOneArrowEachEndingWithAPeriod(t *testing.T) {
	t.Parallel()

	steps := []Text{{Key: "fake.close"}, {Key: "fake.ended"}}

	tests := []struct {
		name  string
		color bool
		want  string
	}{
		{
			name: "without_color",
			want: "\n  → Close it. Then open it again.\n",
		},
		{
			name:  "with_color",
			color: true,
			want:  "\n  \x1b[36m→\x1b[0m Close it. Then open it again.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, _ := blocksConsole(Options{Translator: findingTexts(), Color: tc.color})
			if err := c.Way(steps...); err != nil {
				t.Fatalf("Way() error = %v", err)
			}

			if stdout.String() != tc.want {
				t.Errorf("Way() = %q, want %q", stdout.String(), tc.want)
			}
		})
	}
}

func TestWay_JoinsTheWaysThatFollowEachOtherWrapsUnderTheFirstLetterAndSaysNothingUnderJSON(t *testing.T) {
	t.Parallel()

	long := Text{Key: "fake.reset", Args: []any{`C:\Users\someone\AppData\Local\phpv`}}

	c, stdout, _ := blocksConsole(Options{Translator: findingTexts()})

	for _, way := range [][]Text{{{Key: "fake.ended"}}, {long, {Key: "fake.ended"}}} {
		if err := c.Way(way...); err != nil {
			t.Fatalf("Way() error = %v", err)
		}
	}

	want := "\n  → Then open it again.\n" +
		"  → Run icacls \"C:\\Users\\someone\\AppData\\Local\\phpv\" /reset. Then open it\n" +
		"    again.\n"
	if got := stdout.String(); got != want {
		t.Errorf("two ways = %q, want %q", got, want)
	}

	quiet, out, _ := blocksConsole(Options{Translator: findingTexts(), JSON: true})
	if err := quiet.Way(long); err != nil || out.Len() != 0 {
		t.Errorf("Way() with --json = %v, %q, want no error and no output", err, out.String())
	}
}

func TestFinding_StartsEachFindingAfterAnEmptyLineAndSaysNothingUnderJSON(t *testing.T) {
	t.Parallel()

	finding := Finding{Title: Text{Key: "fake.title"}, Found: Text{Key: "fake.found", Args: []any{"x"}}}

	c, stdout, _ := blocksConsole(Options{Translator: findingTexts()})

	for range 2 {
		if err := c.Finding(finding); err != nil {
			t.Fatalf("Finding() error = %v", err)
		}
	}

	want := "\n  The terminal finds another PHP first\n  It is at x, so phpv use has no effect.\n"
	if got := stdout.String(); got != want+want {
		t.Errorf("two findings = %q, want %q", got, want+want)
	}

	quiet, out, _ := blocksConsole(Options{Translator: findingTexts(), JSON: true})
	if err := quiet.Finding(finding); err != nil || out.Len() != 0 {
		t.Errorf("Finding() with --json = %v, %q, want no error and no output", err, out.String())
	}
}

func TestFindingOf_TakesTheMessageAndTheHintOfTheError(t *testing.T) {
	t.Parallel()

	title := Text{Key: "fake.title"}
	hint := Text{Key: "fake.reset", Args: []any{"C:/a"}}

	tests := []struct {
		name string
		err  error
		want Finding
	}{
		{
			name: "an_error_with_a_hint",
			err:  &UserError{MessageKey: "fake.found", MessageArgs: []any{"C:/a"}, HintKey: "fake.reset", HintArgs: []any{"C:/a"}},
			want: Finding{Title: title, Found: Text{Key: "fake.found", Args: []any{"C:/a"}}, Fix: []Text{hint}},
		},
		{
			name: "an_error_with_no_hint",
			err:  &UserError{MessageKey: "fake.found", MessageArgs: []any{"C:/a"}},
			want: Finding{Title: title, Found: Text{Key: "fake.found", Args: []any{"C:/a"}}},
		},
		{
			name: "an_error_that_phpv_did_not_expect",
			err:  errors.New("boom"),
			want: Finding{
				Title: title,
				Found: Text{Key: "console.unexpected"},
				Fix:   []Text{{Key: "console.unexpected_hint"}},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, FindingOf(title, tc.err, nil)); diff != "" {
				t.Errorf("FindingOf() (-want +got):\n%s", diff)
			}
		})
	}
}
