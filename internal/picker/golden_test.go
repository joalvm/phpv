package picker

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// assertGolden compares got with testdata/<TestName>.golden, and rewrites
// the file instead when the tests run with -update, a flag that teatest
// declares. A subtest has its file in the folder of its test.
func assertGolden(t *testing.T, got string) {
	t.Helper()

	name := filepath.Join("testdata", t.Name()+".golden")

	if flag.Lookup("update").Value.String() == "true" {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", name, err)
		}

		if err := os.WriteFile(name, []byte(got), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if diff := cmp.Diff(string(want), got); diff != "" {
		t.Errorf("the frame differs from %s (-want +got):\n%s", name, diff)
	}
}

// golden is a box drawn by a terminal of some size.
type golden struct {
	name   string
	build  func(*testing.T, int) (Options, choice)
	rows   int
	keys   []string
	width  int
	height int
	color  bool
}

func phpGoldenBox(t *testing.T, rows int) (Options, choice) {
	t.Helper()

	opts := phpBox(t)
	opts.Rows = nil

	for i := range rows {
		row := Row{Cells: cells(fmt.Sprintf("PHP 8.%d", rows-i), fmt.Sprintf("8.%d.%d", rows-i, 10+i), "", "installed")}
		if i == 1 {
			row.Mark = MarkThere
			row.Cells[3].Text = "ACTIVE"
			row.Cells[2].Text = "the one it sets"
		}

		if i == rows-1 {
			row.Cells[2].Text = "the lowest it asks for"
			row.Cells[3].Text = "will be installed"
		}

		opts.Rows = append(opts.Rows, row)
	}

	opts.Start = 0

	return opts, choiceOne
}

func extensionsGoldenBox(t *testing.T, rows int) (Options, choice) {
	t.Helper()

	opts := extensionsBox(t)
	opts.Rows = nil

	for i := range rows {
		row := Row{
			Cells:  cells(fmt.Sprintf("ext_%02d", i+1), "composer.json", "off", "turns on"),
			Detail: func(int) string { return fmt.Sprintf("ext_%02d: asked for by composer.json", i+1) },
			Marked: true,
		}

		switch i % 7 {
		case 2:
			row.Mark, row.Marked = MarkThere, false
			row.Cells[2].Text, row.Cells[3].Text = "on", "active"
		case 5:
			row.Mark, row.Marked = MarkWarning, false
			row.Cells[2].Text, row.Cells[3].Text = "missing", "is in PECL"
		}

		opts.Rows = append(opts.Rows, row)
	}

	return opts, choiceSeveral
}

func goldens() []golden {
	var cases []golden

	for name, build := range map[string]func(*testing.T, int) (Options, choice){
		"php": phpGoldenBox, "extensions": extensionsGoldenBox,
	} {
		for _, rows := range []int{1, 4, 12, 30} {
			cases = append(cases, golden{
				name: fmt.Sprintf("%s_%d_rows_cursor_first", name, rows), build: build,
				rows: rows, width: 80, height: 40,
			})
		}

		cases = append(cases,
			golden{
				name: name + "_30_rows_cursor_last", build: build, rows: 30, width: 80, height: 40,
				keys: repeat("down", 29),
			},
			golden{
				name: name + "_30_rows_cursor_scrolls", build: build, rows: 30, width: 80, height: 40,
				keys: repeat("down", 15),
			},
			golden{name: name + "_30_rows_short_terminal", build: build, rows: 30, width: 80, height: 10},
			golden{name: name + "_4_rows_160_columns", build: build, rows: 4, width: 160, height: 24},
			golden{name: name + "_4_rows_60_columns", build: build, rows: 4, width: 60, height: 24},
			golden{name: name + "_4_rows_30_columns", build: build, rows: 4, width: 30, height: 24},
			golden{name: name + "_4_rows_color", build: build, rows: 4, width: 80, height: 24, color: true},
			golden{name: name + "_4_rows_30_columns_color", build: build, rows: 4, width: 30, height: 24, color: true},
			golden{
				name: name + "_30_rows_cursor_scrolls_color", build: build, rows: 30, width: 80, height: 40, color: true,
				keys: repeat("down", 15),
			},
		)
	}

	return cases
}

func TestRender_Golden(t *testing.T) {
	t.Parallel()

	for _, tc := range goldens() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts, choose := tc.build(t, tc.rows)
			opts.Color = tc.color

			m := resized(opts, choose, tc.width, tc.height)
			play(m, tc.keys...)

			assertGolden(t, m.render())
		})
	}
}

func TestRender_GoldenWithAndWithoutAHeader(t *testing.T) {
	t.Parallel()

	for _, withHeader := range []bool{true, false} {
		t.Run(fmt.Sprintf("header_%t", withHeader), func(t *testing.T) {
			t.Parallel()

			opts, choose := extensionsGoldenBox(t, 4)
			if !withHeader {
				opts.Header = nil
			}

			assertGolden(t, resized(opts, choose, 80, 24).render())
		})
	}

	t.Run("a_header_on_the_box_of_php", func(t *testing.T) {
		t.Parallel()

		opts, choose := phpGoldenBox(t, 4)
		opts.Header = cells("version", "patch", "note", "when you press enter")

		assertGolden(t, resized(opts, choose, 80, 24).render())
	})
}
