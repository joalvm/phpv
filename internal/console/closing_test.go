package console

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestClosing_KeepsTheBlocksAfterTheLastRow(t *testing.T) {
	t.Parallel()

	row := func(c *Console) error { return c.Leader(Leader{Label: Value("php.ini of 8.5"), State: Done()}) }
	done := func(c *Console) error { return c.Done("fake.off") }
	info := func(c *Console) error { return c.Info("fake.off") }
	warning := func(c *Console) error { return c.Warning("fake.off") }
	explain := func(c *Console) error { return c.Explain(errNotInstalled, testTable()) }
	dots := func(c *Console) error { return c.Done("console.value", "a ...... b") }
	rest := func(c *Console) error { return c.Rest("fake.off") }

	tests := []struct {
		name  string
		steps []func(c *Console) error
		want  []string
	}{
		{name: "nothing_printed"},
		{name: "no_rows_at_all", steps: []func(c *Console) error{info, done}, want: []string{"  INFO  Off:", "", "  DONE  Off:"}},
		{name: "only_rows", steps: []func(c *Console) error{info, row, row}},
		{name: "blocks_before_and_after_a_row", steps: []func(c *Console) error{info, row, done}, want: []string{"  DONE  Off:"}},
		{
			name:  "a_warning_between_two_groups_of_rows_stays_out",
			steps: []func(c *Console) error{row, warning, row, done},
			want:  []string{"  DONE  Off:"},
		},
		{
			name:  "an_error_explained_on_stderr_comes_in_its_place",
			steps: []func(c *Console) error{row, warning, explain, done},
			want:  []string{"  WARNING  Off:", "", "  ERROR  PHP 8.4 is not installed.", "", "  DONE  Off:"},
		},
		{name: "a_run_of_dots_that_is_no_row", steps: []func(c *Console) error{row, dots}, want: []string{"  DONE  a ...... b"}},
		{name: "a_line_of_what_the_rows_leave_out_is_one_of_them", steps: []func(c *Console) error{row, rest, done}, want: []string{"  DONE  Off:"}},
		{name: "a_line_after_the_rest_of_the_rows", steps: []func(c *Console) error{row, rest}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, _, _ := blocksConsole(Options{})
			for _, step := range tc.steps {
				if err := step(c); err != nil {
					t.Fatalf("print a block: %v", err)
				}
			}

			c.Progress("php.zip", 1, 2)

			if diff := cmp.Diff(tc.want, c.Closing(), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("Closing() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestClosing_WrapsAsTheTerminalShowsTheBlocks(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.long"] = strings.TrimSpace(strings.Repeat("word ", 30))

	for _, columns := range []int{50, 160} {
		c, _, _ := blocksConsole(Options{Translator: texts, Width: func() int { return columns }})
		if err := c.Done("fake.long"); err != nil {
			t.Fatalf("Done() error = %v", err)
		}

		lines := c.Closing()
		if wraps := len(lines) > 1; wraps != (columns == 50) {
			t.Errorf("in %d columns Closing() has %d lines: %q", columns, len(lines), lines)
		}

		for _, line := range lines {
			if Width(line) >= columns {
				t.Errorf("in %d columns Closing() has a line of %d: %q", columns, Width(line), line)
			}
		}
	}
}

func TestClosing_HasNothingWithJSON(t *testing.T) {
	t.Parallel()

	c, _, _ := blocksConsole(Options{JSON: true, Verbose: true})
	if err := c.Done("fake.off"); err != nil {
		t.Fatalf("Done() error = %v", err)
	}

	c.Report(errNotInstalled, testTable())

	if got := c.Closing(); len(got) != 0 {
		t.Errorf("Closing() with --json = %q, want none", got)
	}
}
