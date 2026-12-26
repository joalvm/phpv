package console

import (
	"strings"
	"testing"
)

// listingOf prints names with Listing, and returns what the console wrote.
func listingOf(t *testing.T, color bool, names []string) string {
	t.Helper()

	c, stdout, _ := blocksConsole(Options{Translator: english(), Color: color})

	if err := c.Listing("fake.off", names); err != nil {
		t.Fatalf("Listing() error = %v", err)
	}

	return stdout.String()
}

func TestListing_ShowsTheNamesThatFitInTwoLines(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", 20)

	tests := []struct {
		name  string
		names []string
		want  string
	}{
		{name: "one", names: []string{"gd"}, want: "\n  Off: gd\n"},
		{name: "two", names: []string{"gd", "zip"}, want: "\n  Off: gd, zip\n"},
		{
			name:  "exactly_two_lines",
			names: []string{long, long, long, long, long, long},
			want:  "\n  Off: " + long + ", " + long + ", " + long + ",\n  " + long + ", " + long + ", " + long + "\n",
		},
		{
			name:  "one_too_many",
			names: []string{long, long, long, long, long, long, long},
			want:  "\n  Off: " + long + ", " + long + ", " + long + ",\n  " + long + ", " + long + ", " + long + " and more\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := listingOf(t, false, tc.names); got != tc.want {
				t.Errorf("Listing(%v) = %q, want %q", tc.names, got, tc.want)
			}
		})
	}
}

func TestListing_PaintsOnlyWhatComesBeforeTheNames(t *testing.T) {
	t.Parallel()

	if got, want := listingOf(t, true, []string{"gd", "a`b"}), "\n  \x1b[90mOff:\x1b[0m gd, a`b\n"; got != want {
		t.Errorf("Listing() with color = %q, want %q", got, want)
	}
}

func TestLegend_IsABlockThatTheDetailAfterItDoesNotJoin(t *testing.T) {
	t.Parallel()

	c, stdout, _ := blocksConsole(Options{Translator: english(), Color: true})

	if err := c.Legend("fake.marks"); err != nil {
		t.Fatalf("Legend() error = %v", err)
	}

	if err := c.Detail("fake.marks"); err != nil {
		t.Fatalf("Detail() error = %v", err)
	}

	line := "\n  \x1b[90m·  inherits      missing  no DLL\x1b[0m\n"
	if got := stdout.String(); got != line+line {
		t.Errorf("Legend() then Detail() = %q, want %q twice", got, line)
	}
}

func TestLegend_PaintsAMarkInItsToneInsideTheFaintLine(t *testing.T) {
	t.Parallel()

	c, stdout, _ := blocksConsole(Options{Color: true})
	if err := c.Legend("fake.marked", Toned{Text: "■", Tone: ToneAccent}); err != nil {
		t.Fatalf("Legend() error = %v", err)
	}

	assertGolden(t, stdout.Bytes())
}
