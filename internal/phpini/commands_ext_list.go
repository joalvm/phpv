package phpini

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
)

// listExtensions returns phpv ext list, which prints what the PHP of each
// installed version does with each extension as a table, or the same reading
// as one document with --json. A text keeps the extensions whose name holds it.
func (c commands) listExtensions() *cobra.Command {
	return &cobra.Command{
		Use:   "list [text]",
		Short: c.texts.Text("phpini.ext_list_short"),
		Long:  c.texts.Text("phpini.ext_list_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.MostArguments(cmd.CommandPath(), 1, len(args))
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			version, err := target(cmd)
			if err != nil {
				return err
			}

			s, err := c.service()
			if err != nil {
				return err
			}

			loaded, err := s.LoadedExtensions(cmd.Context(), version)
			if err != nil {
				return err
			}

			if loaded.Notices, err = s.StaleNotices(loaded.Versions); err != nil {
				return err
			}

			return c.printLoaded(loaded, strings.Join(args, ""))
		},
	}
}

// printLoaded prints the report of phpv ext list: the topic, the table of the
// extensions whose name holds text, a warning for each one that some version
// does not load, and the faint line of what to do next; or loaded as its
// document with --json, with only those extensions. With no version installed
// it prints the topic alone.
func (c commands) printLoaded(loaded LoadedExtensions, text string) error {
	if len(loaded.Versions) == 0 {
		if err := c.out.Topic(console.BadgeExtensions, "phpini.ext_list_empty"); err != nil {
			return err
		}

		return c.out.Document(loaded)
	}

	rows := rowsHolding(loaded.Extensions, text)

	title, args := c.loadedTitle(loaded, len(rows), text)
	if err := c.out.Topic(console.BadgeExtensions, title, args...); err != nil {
		return err
	}

	if len(rows) > 0 {
		if err := c.out.Table(c.loadedTable(loaded.Versions, rows)); err != nil {
			return err
		}

		if err := c.warnNotLoaded(loaded.Versions, rows); err != nil {
			return err
		}
	}

	if err := c.warnNotices(loaded.Notices); err != nil {
		return err
	}

	if err := c.out.Detail("phpini.ext_list_change"); err != nil {
		return err
	}

	loaded.Extensions = rows

	return c.out.Document(loaded)
}

// loadedTitle returns the key and the arguments of the topic of phpv ext list,
// when shown of the rows of loaded hold text: how many rows hold it, of how
// many, and the text; or, with no text, how many rows there are and how many
// extensions each version loads, newest first.
func (c commands) loadedTitle(loaded LoadedExtensions, shown int, text string) (string, []any) {
	if text != "" {
		return "phpini.ext_list_matching", []any{shown, len(loaded.Extensions), text}
	}

	counts := make(console.Names, 0, len(loaded.Versions))

	for i, version := range slices.Backward(loaded.Versions) {
		key := "phpini.ext_list_loaded_more"
		if i == len(loaded.Versions)-1 {
			key = "phpini.ext_list_loaded"
		}

		counts = append(counts, c.texts.Text(key, loaded.Loaded[version], version))
	}

	return "phpini.ext_list_title", []any{len(loaded.Extensions), counts}
}

// rowsHolding returns the rows whose name holds text, in any case, in their
// order. With no text it returns them all. It never returns nil, so a document
// prints it as an array.
func rowsHolding(rows []LoadedRow, text string) []LoadedRow {
	text = strings.ToLower(text)
	held := make([]LoadedRow, 0, len(rows))

	for _, row := range rows {
		if strings.Contains(strings.ToLower(row.Name), text) {
			held = append(held, row)
		}
	}

	return held
}
