package phpini

import (
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
)

// getSetting returns phpv ini get, which prints the value that PHP uses
// for a directive and who sets it.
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

			if setting.Notices, err = s.StaleNotices([]string{setting.Version}); err != nil {
				return err
			}

			return c.printSetting(setting)
		},
	}
}

// printSetting prints the value of setting and who sets it, with the file of
// your settings that does,
// and, for a directive that PHP does not know, a warning.
func (c commands) printSetting(setting Setting) error {
	err := c.out.Leader(console.Leader{
		Label: console.Value(setting.Directive),
		Datum: []console.Piece{{Text: console.Value(shownValue(setting.Value)), Tone: console.ToneStrong}},
	})
	if err != nil {
		return err
	}

	if err := c.out.Leader(console.Leader{Label: console.Text{Key: "phpini.get_set_by"}, Datum: c.setterPieces(setting)}); err != nil {
		return err
	}

	if !setting.Known {
		if err := c.out.Warning("phpini.notice_unknown_to_php", setting.Version, setting.Directive); err != nil {
			return err
		}
	}

	if err := c.warnNotices(setting.Notices); err != nil {
		return err
	}

	return c.out.Document(setting)
}

// setterPieces returns the datum that says who sets setting: your settings
// and, faint, their file inside the phpv folder, like config\8.5.toml, or
// that the PHP of the version has that value by default.
func (c commands) setterPieces(setting Setting) []console.Piece {
	var who console.Piece

	switch setting.Layer {
	case SettingFromVersion:
		who = console.Plain("phpini.get_layer_version", setting.Version)
	case SettingFromGlobal:
		who = console.Plain("phpini.get_layer_global")
	default:
		who = console.Plain("phpini.get_by_default", setting.Version)
	}

	pieces := []console.Piece{who}
	if setting.File != "" {
		pieces = append(pieces, console.Faint("console.value", fileInHome(setting.File)))
	}

	return pieces
}

// fileInHome returns the path of file, the one of a layer, from the phpv
// folder: its folder and its name.
func fileInHome(file string) string {
	return filepath.Join(filepath.Base(filepath.Dir(file)), filepath.Base(file))
}
