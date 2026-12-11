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
	}

	cmd.PersistentFlags().String(flagPHP, "", c.texts.Text("phpini.flag_php"))
	cmd.AddCommand(
		c.getSetting(),
		c.directiveCommand("set <directive> <value>", "set", 2, (*Service).SetDirective),
		c.directiveCommand("unset <directive>", "unset", 1, (*Service).UnsetDirective),
		c.iniPaths(),
		c.listSettings(),
		c.editLayer(),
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

// settingGrid returns matrix as the table that phpv ini list prints: the
// header, then a row for each directive, with a column for the global
// layer, one for each version and, when a version gives the effective
// value, one for it.
func (c commands) settingGrid(matrix SettingMatrix) string {
	titles := []string{c.texts.Text("phpini.header_directive"), c.texts.Text("phpini.header_global")}
	titles = append(titles, matrix.Versions...)

	if matrix.EffectiveVersion != nil {
		titles = append(titles, c.texts.Text("phpini.header_effective", *matrix.EffectiveVersion))
	}

	header := make([]console.Cell, 0, len(titles))
	for _, title := range titles {
		header = append(header, console.Cell{Text: title, Tone: console.ToneStrong})
	}

	rows := [][]console.Cell{header}

	for _, row := range matrix.Settings {
		cells := []console.Cell{{Text: row.Directive}, c.valueCell(row.Global)}

		for _, version := range matrix.Versions {
			cells = append(cells, c.valueCell(row.Layers[version]))
		}

		if matrix.EffectiveVersion != nil {
			cells = append(cells, c.valueCell(row.Effective))
		}

		rows = append(rows, cells)
	}

	return c.out.Grid(rows)
}

// valueCell returns the cell of a value, which is nil when the layer
// inherits or the PHP does not know the directive. The empty value reads
// as "".
func (c commands) valueCell(value *string) console.Cell {
	switch {
	case value == nil:
		return console.Cell{Text: c.texts.Text("phpini.cell_inherit"), Tone: console.ToneFaint}
	case *value == "":
		return console.Cell{Text: `""`}
	}

	return console.Cell{Text: *value}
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
			if err != nil {
				return err
			}

			return c.printEdit(result)
		},
	}

	force = c.addForce(cmd)

	return cmd
}

// printEdit prints how an edit ended: what it changed, when it applied the
// copy, and otherwise that nothing was written.
func (c commands) printEdit(result EditResult) error {
	if result.Outcome == EditApplied {
		return c.printWriting(result.Writing)
	}

	return c.out.Print(c.texts.Text("phpini.edit_"+string(result.Outcome)), result.Writing)
}

// consoleDialogue is the Dialogue of phpv ini edit: its questions go
// through the console.
type consoleDialogue struct {
	commands
}

// Interactive reports whether a question reaches the user.
func (d consoleDialogue) Interactive() bool {
	return d.out.Interactive()
}

// Saved asks whether the user saved the copy.
func (d consoleDialogue) Saved() (bool, error) {
	return d.out.Ask(d.texts.Text("phpini.edit_apply"))
}

// Again says why the copy cannot be applied, and asks whether to open it
// again. Where no question reaches the user it says nothing: the error
// that stops the command says it.
func (d consoleDialogue) Again(problem error) (bool, error) {
	if !d.out.Interactive() {
		return false, nil
	}

	if err := d.out.Explain(problem, ErrorTable()); err != nil {
		return false, err
	}

	return d.out.Ask(d.texts.Text("phpini.edit_again"))
}
