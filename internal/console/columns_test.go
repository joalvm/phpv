package console

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestColumns_SetsTwoSpacesBetweenColumnsAndCutsWhereTheLineEnds(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{{Text: "name"}, {Text: "state"}, {Text: "asked by"}},
		{{Text: "gd"}, {Text: "off"}, {Text: "composer.json"}},
	}

	tests := []struct {
		name  string
		width int
		want  []string
	}{
		{name: "with_room", width: 40, want: []string{
			"  name    state     asked by",
			"  " + strings.Repeat("─", 37),
			"  gd      off       composer.json",
		}},
		{name: "with_a_last_column_cut", width: 26, want: []string{
			"  name    state     aske…",
			"  " + strings.Repeat("─", 23),
			"  gd      off       comp…",
		}},
		{name: "with_no_room_for_a_column", width: 13, want: []string{
			"  name    s…",
			"  " + strings.Repeat("─", 10),
			"  gd      o…",
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, stdout, _ := blocksConsole(Options{Translator: blockTexts(), Width: func() int { return tc.width }})

			if err := out.Columns(rows, 6, 8); err != nil {
				t.Fatalf("Columns() error = %v", err)
			}

			got := strings.Split(strings.Trim(stdout.String(), "\n"), "\n")
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Columns() at %d columns (-want +got):\n%s", tc.width, diff)
			}
		})
	}
}
