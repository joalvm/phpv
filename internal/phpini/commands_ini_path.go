package phpini

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
)

// iniPaths returns phpv ini path, which prints where your settings and the
// php.ini are.
func (c commands) iniPaths() *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: c.texts.Text("phpini.ini_path_short"),
		Long:  c.texts.Text("phpini.ini_path_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.ExactArguments(cmd.CommandPath(), 0, len(args))
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			version, err := target(cmd)
			if err != nil {
				return err
			}

			s, err := c.service()
			if err != nil {
				return err
			}

			paths, err := s.Paths(version)
			if err != nil {
				return err
			}

			return c.printPaths(s.home.Root(), paths)
		},
	}
}

// printPaths prints what phpv ini path says of paths, each file from the
// phpv folder at root, or paths as its document with --json.
func (c commands) printPaths(root string, paths Paths) error {
	if err := c.out.Topic(console.BadgeSettings, "phpini.ini_path_title", root); err != nil {
		return err
	}

	if err := c.pathRow(root, paths.GlobalLayer, console.Text{Key: "phpini.path_global"}); err != nil {
		return err
	}

	if paths.Version != nil && paths.VersionLayer != nil && paths.PHPIni != nil {
		label := console.Text{Key: "phpini.path_version", Args: []any{*paths.Version}}
		if err := c.pathRow(root, *paths.VersionLayer, label); err != nil {
			return err
		}

		label = console.Text{Key: "phpini.path_php_ini", Args: []any{*paths.Version}}
		if err := c.pathRow(root, *paths.PHPIni, label); err != nil {
			return err
		}
	}

	return c.out.Document(paths)
}

// pathRow prints the row of the file at path, named from the phpv folder at
// root.
func (c commands) pathRow(root, path string, label console.Text) error {
	file, err := filepath.Rel(root, path)
	if err != nil {
		return fmt.Errorf("name %s from the phpv folder: %w", path, err)
	}

	return c.out.Leader(console.Leader{Label: label, Datum: []console.Piece{{Text: console.Value(file)}}})
}
