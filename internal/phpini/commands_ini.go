package phpini

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
)

// flagChanged keeps only the directives that a layer sets.
const flagChanged = "changed"

// directiveWriter changes one directive of a layer: SetDirective or
// UnsetDirective.
type directiveWriter func(*Service, context.Context, DirectiveRequest) (Writing, error)

// ini returns phpv ini, the group of the setting commands.
func (c commands) ini() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ini",
		Short: c.texts.Text("phpini.ini_short"),
		Long:  c.texts.Text("phpini.ini_long"),
		RunE:  runGroup,
	}

	cmd.PersistentFlags().String(flagPHP, "", c.texts.Text("phpini.flag_php"))
	cmd.AddCommand(
		c.getSetting(),
		c.directiveCommand("set <directive> <value>", "set", 2, (*Service).SetDirective),
		c.directiveCommand("unset <directive>", "unset", 1, (*Service).UnsetDirective),
		c.iniPaths(),
		c.listSettings(),
		c.editLayer(),
		c.importHandEdits(),
	)

	return cmd
}

// getSetting returns phpv ini get, which prints the value that PHP uses
// for a directive and the layer that sets it.
func (c commands) getSetting() *cobra.Command {
	return &cobra.Command{
		Use:   "get <directive>",
		Short: c.texts.Text("phpini.ini_get_short"),
		Long:  c.texts.Text("phpini.ini_get_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.ExactArguments(cmd.CommandPath(), 1, len(args))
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

			setting, err := s.GetSetting(cmd.Context(), version, args[0])
			if err != nil {
				return err
			}

			return c.printSetting(setting)
		},
	}
}

// printSetting prints the value of setting and where it comes from, and,
// for a directive that PHP does not know, a notice on stderr.
func (c commands) printSetting(setting Setting) error {
	value := setting.Value
	if value == "" {
		value = `""`
	}

	text := c.texts.Text("phpini.get_value", setting.Directive, value, c.settingLayerText(setting))
	if err := c.out.Print(text, setting); err != nil {
		return err
	}

	if setting.Known {
		return nil
	}

	return c.out.Warn(c.texts.Text("phpini.notice_unknown_to_php", setting.Version, setting.Directive))
}

// settingLayerText says in a sentence the layer that sets setting.
func (c commands) settingLayerText(setting Setting) string {
	switch setting.Layer {
	case SettingFromVersion:
		return c.texts.Text("phpini.layer_version", setting.Version)
	case SettingFromGlobal:
		return c.texts.Text("phpini.layer_global")
	}

	return c.texts.Text("phpini.layer_base")
}

// directiveCommand returns phpv ini <name>, which changes one directive
// of a layer with write. Its first argument is the directive and, when it
// takes two, the second is the value.
func (c commands) directiveCommand(use, name string, arguments int, write directiveWriter) *cobra.Command {
	var force *bool

	cmd := &cobra.Command{
		Use:   use,
		Short: c.texts.Text("phpini.ini_" + name + "_short"),
		Long:  c.texts.Text("phpini.ini_" + name + "_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.ExactArguments(cmd.CommandPath(), arguments, len(args))
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			req := DirectiveRequest{Directive: args[0], Force: *force}
			if len(args) > 1 {
				req.Value = args[1]
			}

			return c.writeDirective(cmd, req, write)
		},
	}

	force = c.addForce(cmd)

	return cmd
}

// writeDirective builds the Service, changes the directive of req in the
// layer that --php names with write, and prints what it did.
func (c commands) writeDirective(cmd *cobra.Command, req DirectiveRequest, write directiveWriter) error {
	version, err := target(cmd)
	if err != nil {
		return err
	}

	s, err := c.service()
	if err != nil {
		return err
	}

	req.Version = version

	return c.printAfter(cmd.Context(), func(ctx context.Context) (Writing, error) { return write(s, ctx, req) })
}

// iniPaths returns phpv ini path, which prints where the layers and the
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

			return c.out.Print(c.pathLines(paths), paths)
		},
	}
}

// pathLines returns paths as the lines that phpv ini path prints, each
// path with its name.
func (c commands) pathLines(paths Paths) string {
	lines := []string{c.texts.Text("phpini.path_global_layer", paths.GlobalLayer)}

	if paths.Version != nil && paths.VersionLayer != nil && paths.PHPIni != nil {
		lines = append(lines,
			c.texts.Text("phpini.path_version_layer", *paths.Version, *paths.VersionLayer),
			c.texts.Text("phpini.path_php_ini", *paths.Version, *paths.PHPIni),
		)
	}

	return strings.Join(lines, "\n")
}

// listSettings returns phpv ini list, which prints the matrix of settings
// as a table, or as one document with --json.
func (c commands) listSettings() *cobra.Command {
	changed := new(bool)

	cmd := &cobra.Command{
		Use:   "list [text]",
		Short: c.texts.Text("phpini.ini_list_short"),
		Long:  c.texts.Text("phpini.ini_list_long"),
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

			req := SettingMatrixRequest{Version: version, Changed: *changed}
			if len(args) > 0 {
				req.Text = args[0]
			}

			matrix, err := s.SettingMatrix(cmd.Context(), req)
			if err != nil {
				return err
			}

			return c.out.Print(c.settingGrid(matrix), matrix)
		},
	}

	console.AddSwitch(cmd.Flags(), changed, flagChanged, "", c.texts.Text("phpini.flag_changed"))

	return cmd
}

// editLayer returns phpv ini edit, which opens a copy of a layer in the
// text editor of the user and applies it.
func (c commands) editLayer() *cobra.Command {
	var force *bool

	cmd := &cobra.Command{
		Use:   "edit",
		Short: c.texts.Text("phpini.ini_edit_short"),
		Long:  c.texts.Text("phpini.ini_edit_long"),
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

			result, err := s.Edit(cmd.Context(), EditRequest{Version: version, Force: *force, Dialogue: consoleDialogue{c}})
			if result.Kept != "" {
				return &console.NotedError{Err: err, Note: console.Text{Key: "phpini.edit_kept", Args: []any{result.Kept}}}
			}

			if err != nil {
				return err
			}

			return c.printEdit(result)
		},
	}

	force = c.addForce(cmd)

	return cmd
}

// importHandEdits returns phpv ini import, which moves the hand edits of
// php.ini into the layer of its version.
func (c commands) importHandEdits() *cobra.Command {
	return &cobra.Command{
		Use:   "import",
		Short: c.texts.Text("phpini.ini_import_short"),
		Long:  c.texts.Text("phpini.ini_import_long"),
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

			result, err := s.Import(cmd.Context(), ImportRequest{Version: version})
			if err != nil {
				return err
			}

			return c.printImport(result)
		},
	}
}
