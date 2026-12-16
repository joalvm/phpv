package consoletest_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestDetail_BreaksItsTextBetweenWordsUnderTheSameIndent(t *testing.T) {
	t.Parallel()

	got := consoletest.Detail("Could not announce the change of the user environment: a window did not answer in time")
	want := "\n  Could not announce the change of the user environment: a window did not\n  answer in time\n"

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Detail mismatch (-want +got):\n%s", diff)
	}
}

func TestPiece_KeepsAPathWithSpacesOnOneLine(t *testing.T) {
	t.Parallel()

	got := consoletest.ErrorBlock(consoletest.Piece(`C:\Users\a b\My Folder\x`)+" is on a drive that cannot hold the link that phpv switches", "Try again")
	want := "\n  ERROR  C:\\Users\\a b\\My Folder\\x is on a drive that cannot hold the link that\n         phpv switches.\n\n  → Try again\n"

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ErrorBlock with a piece mismatch (-want +got):\n%s", diff)
	}
}

func TestExplained_IsTheErrorBlockWithoutItsHint(t *testing.T) {
	t.Parallel()

	got := consoletest.Explained("The layer global.toml cannot be used at \"memory_limit\": it is an array")
	want := "\n  ERROR  The layer global.toml cannot be used at \"memory_limit\": it is an\n         array.\n"

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Explained mismatch (-want +got):\n%s", diff)
	}
}

func TestErrorBlock_AddsThePeriodOfTheMessageAndNoneToTheHint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, message, hint, want string
	}{
		{"no_period", "Could not read it", "Try again", "\n  ERROR  Could not read it.\n\n  → Try again\n"},
		{"period_kept", "Could not read it.", "Try again", "\n  ERROR  Could not read it.\n\n  → Try again\n"},
		{"empty_message", "", "Try again", "\n  ERROR  .\n\n  → Try again\n"},
		{
			"long_message_and_hint",
			"PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and Windows has none",
			"Install it from http://127.0.0.1:49973/vc_redist.x64.exe, then run the command again",
			"\n  ERROR  PHP 8.5 needs the Visual C++ Redistributable 14.40 or newer, and\n         Windows has none.\n\n" +
				"  → Install it from http://127.0.0.1:49973/vc_redist.x64.exe, then run the\n    command again\n",
		},
		{
			"a_word_wider_than_the_line_stays_whole",
			"Could not read C:/a/very/long/path/that/goes/on/and/on/and/on/and/on/and/on/and/on/and/on/and/on/file.txt now",
			"Try again",
			"\n  ERROR  Could not read\n         C:/a/very/long/path/that/goes/on/and/on/and/on/and/on/and/on/and/on/and/on/and/on/file.txt\n         now.\n\n  → Try again\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, consoletest.ErrorBlock(tc.message, tc.hint)); diff != "" {
				t.Errorf("ErrorBlock(%q, %q) mismatch (-want +got):\n%s", tc.message, tc.hint, diff)
			}
		})
	}
}

func TestQuestion_PutsTheAnswersAfterTheLastWordAndTheArrowBelow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, question, choices, want string
	}{
		{"short", "Use PHP 8.6 from now on?", "[yes/no]", "\n  Use PHP 8.6 from now on? [yes/no]\n  › "},
		{"spanish", "¿Usar PHP 8.6 desde ahora?", "[sí/no]", "\n  ¿Usar PHP 8.6 desde ahora? [sí/no]\n  › "},
		{
			"long",
			"Install the latest Visual C++ Redistributable from Microsoft now? Windows asks for administrator rights.",
			"[yes/no]",
			"\n  Install the latest Visual C++ Redistributable from Microsoft now? Windows\n  asks for administrator rights. [yes/no]\n  › ",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, consoletest.Question(tc.question, tc.choices)); diff != "" {
				t.Errorf("Question(%q, %q) mismatch (-want +got):\n%s", tc.question, tc.choices, diff)
			}
		})
	}
}

func TestNext_PutsTheArrowBeforeTheTextAndBreaksItUnderTheText(t *testing.T) {
	t.Parallel()

	got := consoletest.Next("See how to remove it with phpv doctor, and open a new terminal after it, so the PATH is read again")
	want := "\n  → See how to remove it with phpv doctor, and open a new terminal after it, so\n    the PATH is read again\n"

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Next mismatch (-want +got):\n%s", diff)
	}
}

func TestBlock_PutsTheWordOfTheBadgeBeforeTheText(t *testing.T) {
	t.Parallel()

	got := consoletest.Block("AVISO", "No hay ningún php.exe en el PATH.")
	want := "\n  AVISO  No hay ningún php.exe en el PATH.\n"

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Block mismatch (-want +got):\n%s", diff)
	}
}

func TestWarningAndDone_PutTheirBadgeBeforeTheTextAndBreakItUnderTheText(t *testing.T) {
	t.Parallel()

	text := "A running program still uses " + consoletest.Piece(`C:\a b\x`) + ", so phpv removes it on a later run."
	tests := []struct {
		name string
		got  string
		want string
	}{
		{
			name: "warning",
			got:  consoletest.Warning(text),
			want: "\n  WARNING  A running program still uses C:\\a b\\x, so phpv removes it on a later\n           run.\n",
		},
		{name: "done", got: consoletest.Done("PHP 8.4 removed."), want: "\n  DONE  PHP 8.4 removed.\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, tc.got); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCollapsed_ReadsALeaderLineAsItsWordsWhateverTheWidth(t *testing.T) {
	t.Parallel()

	text := "\n  php.ini of 8.4 ........ 117 ms DONE\n  gd ....... TURNED ON\n  see\n  more...\n"

	if diff := cmp.Diff("php.ini of 8.4 117 ms DONE gd TURNED ON see more...", consoletest.Collapsed(text)); diff != "" {
		t.Errorf("Collapsed() (-want +got):\n%s", diff)
	}
}

func TestUnpainted_TakesTheColorOutAndLeavesAPlainTextAsItIs(t *testing.T) {
	t.Parallel()

	tests := map[string][2]string{
		"painted": {"\x1b[1;32mDONE\x1b[0m done \x1b[90m...\x1b[0m", "DONE done ..."},
		"plain":   {"DONE done ...\n", "DONE done ...\n"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := consoletest.Unpainted(tc[0]); got != tc[1] {
				t.Errorf("Unpainted(%q) = %q, want %q", tc[0], got, tc[1])
			}
		})
	}
}
