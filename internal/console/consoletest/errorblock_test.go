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
