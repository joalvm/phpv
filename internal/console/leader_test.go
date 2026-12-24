package console

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

// leaderOutput prints l and returns its line without the empty line before
// it and the line break after it.
func leaderOutput(t *testing.T, opts Options, l Leader) string {
	t.Helper()

	c, stdout, _ := blocksConsole(opts)
	if err := c.Leader(l); err != nil {
		t.Fatalf("Leader() error = %v", err)
	}

	return strings.TrimSuffix(strings.TrimPrefix(stdout.String(), "\n"), "\n")
}

func TestLeader_FillsTheLineToItsWidth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		l    Leader
		want string
	}{
		{
			name: "label_datum_and_state",
			l:    Leader{Label: Value("php.ini of 8.5"), Datum: []Piece{Faint("console.value", "98 ms")}, State: Done()},
			want: "  php.ini of 8.5 ................................................... 98 ms DONE",
		},
		{
			name: "label_and_state",
			l:    Leader{Label: Value("pdo_firebird"), State: DoesNotLoad()},
			want: "  pdo_firebird .................................................. DOES NOT LOAD",
		},
		{
			name: "label_alone",
			l:    Leader{Label: Value("8.5.13")},
			want: "  8.5.13 " + strings.Repeat(".", 70),
		},
		{
			name: "two_pieces_of_datum",
			l:    Leader{Label: Value("Set by"), Datum: []Piece{Plain("console.value", "PHP 8.5"), Faint("console.value", "8.5.toml")}},
			want: "  Set by " + strings.Repeat(".", 53) + " PHP 8.5 8.5.toml",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := leaderOutput(t, Options{Translator: english()}, tc.l)
			if got != tc.want {
				t.Errorf("Leader(%+v) =\n%q\nwant\n%q", tc.l, got, tc.want)
			}

			if n := utf8.RuneCountInString(got); n != fileWidth {
				t.Errorf("Leader(%+v) is %d columns wide, want %d", tc.l, n, fileWidth)
			}
		})
	}
}

func TestLeader_KeepsTwoDotsAndNeverCutsAText(t *testing.T) {
	t.Parallel()

	room := fileWidth - indent
	label := strings.Repeat("a", room-len(" .. DONE")-len(" 98 ms"))

	tests := []struct {
		name  string
		label string
		want  int
	}{
		{name: "two_dots_of_room", label: label, want: fileWidth},
		{name: "one_dot_of_room", label: label + "a", want: fileWidth + 1},
		{name: "longer_than_the_line", label: strings.Repeat("b", 100), want: indent + 100 + len(" .. 98 ms DONE")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			l := Leader{Label: Value(tc.label), Datum: []Piece{Faint("console.value", "98 ms")}, State: Done()}
			got := leaderOutput(t, Options{Translator: english()}, l)

			if n := utf8.RuneCountInString(got); n != tc.want {
				t.Errorf("Leader() is %d columns wide, want %d: %q", n, tc.want, got)
			}

			if want := "  " + tc.label + " .. 98 ms DONE"; tc.want != fileWidth && got != want {
				t.Errorf("Leader() = %q, want the whole texts with two dots, %q", got, want)
			}
		})
	}
}

func TestLeader_AccentedLettersTakeOneColumnEach(t *testing.T) {
	t.Parallel()

	plain := leaderOutput(t, Options{Translator: spanish()}, Leader{Label: Value("extension"), State: Done()})
	accented := leaderOutput(t, Options{Translator: spanish()}, Leader{Label: Value("extensión ñandú"), State: Done()})

	for _, line := range []string{plain, accented} {
		if n := utf8.RuneCountInString(line); n != fileWidth {
			t.Errorf("Leader() = %q is %d columns wide, want %d", line, n, fileWidth)
		}
	}
}

func TestLeader_PaintsTheDotsTheDatumAndTheState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		state State
		sgr   string
		word  string
	}{
		{name: "good", state: Done(), sgr: "1;32", word: "DONE"},
		{name: "bad", state: Failed(), sgr: "1;91", word: "FAILED"},
		{name: "warning", state: Kept(), sgr: "1;33", word: "KEPT"},
		{name: "accent", state: Installed(), sgr: "36", word: "INSTALLED"},
		{name: "installed_with_a_newer_patch", state: InstalledBehind(), sgr: "1;33", word: "INSTALLED"},
		{name: "faint", state: AlreadySo(), sgr: "90", word: "ALREADY SO"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			l := Leader{Label: Value("a"), Datum: []Piece{Faint("console.value", "9 ms")}, State: tc.state}
			got := leaderOutput(t, Options{Translator: english(), Color: true}, l)

			// The dots take what the datum and the word leave of the 79 columns.
			dots := strings.Repeat(".", 69-len(tc.word))
			want := "  a \x1b[2;90m" + dots + "\x1b[0m \x1b[90m9 ms\x1b[0m \x1b[" + tc.sgr + "m" + tc.word + "\x1b[0m"
			if got != want {
				t.Errorf("Leader() with color = %q, want %q", got, want)
			}
		})
	}
}

func TestLeader_ATonedArgumentOfTheDatumKeepsItsToneInTheTextAroundIt(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.count"] = "%s, and PHP already includes 9"

	l := Leader{Label: Value("Extensions"), Datum: []Piece{Plain("fake.count", Name("14 of 14"))}}

	plain := leaderOutput(t, Options{Translator: texts}, l)
	if want := "  Extensions " + strings.Repeat(".", 79-2-len("Extensions")-1-1-len("14 of 14, and PHP already includes 9")) + " 14 of 14, and PHP already includes 9"; plain != want {
		t.Errorf("Leader() = %q, want %q", plain, want)
	}

	painted := leaderOutput(t, Options{Translator: texts, Color: true}, l)
	if want := " \x1b[1m14 of 14\x1b[0m, and PHP already includes 9"; !strings.HasSuffix(painted, want) {
		t.Errorf("Leader() with color = %q, want it to end with %q", painted, want)
	}
}

func TestLeader_ANameGoesTwoColumnsBeforeItsLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		label Text
		tone  Tone
		start string
	}{
		{name: "a_name_and_a_label", label: Value("8.5.13"), start: "  \x1b[1m8.5\x1b[0m  8.5.13 \x1b[2;90m.."},
		{name: "a_label_in_a_tone", label: Value("8.5.13"), tone: ToneFaint, start: "  \x1b[1m8.5\x1b[0m  \x1b[90m8.5.13\x1b[0m \x1b[2;90m.."},
		{name: "a_name_alone", start: "  \x1b[1m8.5\x1b[0m  \x1b[2;90m.."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			l := Leader{Name: Piece{Text: Value("8.5"), Tone: ToneStrong}, Label: tc.label, LabelTone: tc.tone, State: Active()}

			got := leaderOutput(t, Options{Translator: english(), Color: true}, l)
			if !strings.HasPrefix(got, tc.start) || utf8.RuneCountInString(stripSequences(got)) != fileWidth {
				t.Errorf("Leader() = %q, want %d columns that start with %q", got, fileWidth, tc.start)
			}
		})
	}
}

func TestMoved_ShowsTheOldValueOnlyWhenThereIsOne(t *testing.T) {
	t.Parallel()

	for from, want := range map[string]string{
		"8.5.13": " 8.5.13 \x1b[90m→\x1b[0m \x1b[1m8.5.14\x1b[0m",
		"":       "\x1b[0m \x1b[1m8.5.14\x1b[0m",
	} {
		got := leaderOutput(t, Options{Translator: english(), Color: true}, Leader{Label: Value("a"), Datum: Moved(from, "8.5.14")})
		if !strings.HasSuffix(got, want) {
			t.Errorf("Leader() of Moved(%q, 8.5.14) = %q, want it to end with %q", from, got, want)
		}
	}
}

func TestLeader_DoesNotPaintWithColorOff(t *testing.T) {
	t.Parallel()

	l := Leader{Label: Value("a"), Datum: []Piece{Faint("console.value", "9 ms")}, State: Done()}

	if got := leaderOutput(t, Options{Translator: english()}, l); strings.Contains(got, "\x1b") {
		t.Errorf("Leader() with color off = %q, want no escape byte", got)
	}
}

func TestOptions_TheBarOfADownloadFillsTheTerminal(t *testing.T) {
	t.Parallel()

	var (
		out     bytes.Buffer
		columns int
	)

	c := New(Options{Stdout: &out, Stderr: &out, StderrIsTerminal: true, Translator: english(), StderrWidth: func() int { return columns }})

	for _, columns = range []int{40, 80, 160} {
		out.Reset()
		c.ClearProgress()
		c.Progress("php.zip", 99<<20, 100<<20)

		if got := Width(out.String()[strings.LastIndexByte(out.String(), '\r')+1:]); got > columns-1 || got < columns-6 {
			t.Errorf("the line of progress has %d columns in a terminal of %d: %q", got, columns, out.String())
		}
	}
}

func TestOptions_EveryLineFollowsTheWidthOfTheTerminal(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.long"] = strings.Repeat("A sentence that is longer than one of the lines of a terminal. ", 5)

	var (
		out     bytes.Buffer
		columns int
	)

	// One console prints in a window that changes size.
	c := New(Options{Stdout: &out, Translator: texts, Width: func() int { return columns }})

	for _, columns = range []int{41, 140, 80} {
		out.Reset()

		if err := errors.Join(
			c.Leader(Leader{Label: Value("PHP"), State: Done()}),
			c.Done("fake.long"),
			c.Table([][]Cell{{{Text: "a"}, {Text: "b"}}, {{Text: "1"}, {Text: "2"}}}),
		); err != nil {
			t.Fatal(err)
		}

		widest := 0
		for line := range strings.SplitSeq(out.String(), "\n") {
			widest = max(widest, Width(line))
		}

		if widest != columns-1 {
			t.Errorf("the widest line in a terminal of %d columns has %d, want all but the last:\n%s", columns, widest, out.String())
		}
	}
}

func TestIsLeader_TellsALeaderLineFromAnyOtherLine(t *testing.T) {
	t.Parallel()

	for _, color := range []bool{false, true} {
		line := leaderOutput(t, Options{Color: color, Width: func() int { return 60 }}, Leader{Label: Value("PHP 8.4"), State: Done()})

		if !IsLeader(line) {
			t.Errorf("IsLeader(%q) = false, want true (color %v)", line, color)
		}
	}

	tests := []struct {
		name string
		line string
	}{
		{"a_message", "  DONE  PHP 8.4 is installed."},
		{"a_text_that_ends_with_dots", "  INFO  Looking for new patches..."},
		{"an_empty_line", ""},
		{"a_single_dot", "  one . only"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if IsLeader(tt.line) {
				t.Errorf("IsLeader(%q) = true, want false", tt.line)
			}
		})
	}
}
