package app

import (
	"cmp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// noOptions is the annotation of a command whose help lists no option: none
// changes what it prints.
const noOptions = "phpv:no-options"

// helpGroup is a title of the help of phpv and the commands under it, each
// named by its path from phpv, "" for phpv itself.
type helpGroup struct {
	titleKey string
	commands []string
}

// helpGroups returns the groups of the help of phpv, in the order it prints
// them. The first one, phpv itself, has no title.
func helpGroups() []helpGroup {
	return []helpGroup{
		{commands: []string{""}},
		{titleKey: "app.group_project", commands: []string{"sync"}},
		{titleKey: "app.group_versions", commands: []string{"list", "install", "use", "update", "uninstall", "current"}},
		{titleKey: "app.group_extensions", commands: []string{"ext list", "ext enable", "ext disable"}},
		{titleKey: "app.group_settings", commands: []string{
			"ini list", "ini get", "ini set", "ini unset", "ini edit", "ini import", "ini path",
		}},
		{titleKey: "app.group_machine", commands: []string{"doctor", "setup", "self-update", "completion"}},
	}
}

// showHelp prints the help of cmd through out, in the language of texts. It
// is what cobra runs for --help, for phpv help and for a group of commands
// that runs alone. A write that fails has no stream left to report to.
func showHelp(out *console.Console, texts *i18n.Translator, version string) func(*cobra.Command, []string) {
	return func(cmd *cobra.Command, _ []string) {
		_ = out.Help(helpFor(cmd, texts, version))
	}
}

// helpFor returns the help of cmd: for phpv, what it is and its commands by
// group; for any other command, its long text, its usage, its commands and its
// flags, and the flags that every command takes, unless it says that none
// changes it.
func helpFor(cmd *cobra.Command, texts *i18n.Translator, version string) console.Help {
	if !cmd.HasParent() {
		return rootHelp(cmd, texts, version)
	}

	help := console.Help{
		Lead:     cmp.Or(cmd.Long, cmd.Short),
		Sections: []console.HelpSection{usageOf(cmd, texts)},
	}

	if rows := commandRows(cmd.Commands()); len(rows) > 0 {
		help.Sections = append(help.Sections, console.HelpSection{Title: texts.Text("app.commands_title"), Rows: rows})
		help.Foot = texts.Text("app.more_help", cmd.CommandPath()+" "+cmd.Commands()[0].Name())
	}

	if _, plain := cmd.Annotations[noOptions]; plain {
		return help
	}

	return flagged(help, cmd, texts)
}

// flagged returns help with the flags of cmd after its other sections.
func flagged(help console.Help, cmd *cobra.Command, texts *i18n.Translator) console.Help {
	help.Sections = append(help.Sections,
		console.HelpSection{Title: texts.Text("app.flags_title"), Rows: flagRows(cmd.LocalFlags())},
		console.HelpSection{Title: texts.Text("app.global_flags_title"), Rows: flagRows(cmd.InheritedFlags())},
	)

	return help
}

// rootHelp returns the help of phpv: its name, its version and what it is on
// one line, and its commands in the groups of helpGroups, each with its short
// text.
func rootHelp(root *cobra.Command, texts *i18n.Translator, version string) console.Help {
	help := console.Help{
		Head: []console.HelpSpan{
			{Text: root.Name(), Tone: console.ToneStrong},
			{Text: " "},
			{Text: version, Tone: console.ToneStrong},
			{Text: "   "},
			{Text: root.Short, Tone: console.ToneFaint},
		},
		Foot: texts.Text("app.more_help", root.Name()+" sync"),
	}

	for _, group := range helpGroups() {
		var section console.HelpSection
		if group.titleKey != "" {
			section.Title = texts.Text(group.titleKey)
		}

		for _, path := range group.commands {
			section.Rows = append(section.Rows, rootRow(root, texts, path))
		}

		help.Sections = append(help.Sections, section)
	}

	return help
}

// rootRow returns the line of the help of phpv for the command at path, "" for
// phpv itself, whose short text is the head line.
func rootRow(root *cobra.Command, texts *i18n.Translator, path string) console.HelpRow {
	if path == "" {
		return console.HelpRow{Name: root.Name(), About: texts.Text("app.help_screen")}
	}

	// A path that names no command leaves its line with no text, which the
	// tests of the groups find.
	cmd, _, err := root.Find(strings.Fields(path))
	if err != nil {
		return console.HelpRow{Name: path}
	}

	return console.HelpRow{Name: path, About: cmd.Short}
}

// usageOf returns the usage lines of cmd: how to run it, when it runs, and
// how to run one of its commands.
func usageOf(cmd *cobra.Command, texts *i18n.Translator) console.HelpSection {
	section := console.HelpSection{Title: texts.Text("app.usage_title")}

	if cmd.Runnable() && !cmd.HasAvailableSubCommands() {
		section.Rows = append(section.Rows, console.HelpRow{Name: cmd.UseLine()})
	}

	if cmd.HasAvailableSubCommands() {
		section.Rows = append(section.Rows, console.HelpRow{Name: cmd.CommandPath() + " [command]"})
	}

	return section
}

// commandRows returns a row for each of commands that a user can run.
func commandRows(commands []*cobra.Command) []console.HelpRow {
	var rows []console.HelpRow

	for _, sub := range commands {
		if sub.IsAvailableCommand() {
			rows = append(rows, console.HelpRow{Name: sub.Name(), About: sub.Short})
		}
	}

	return rows
}

// flagRows returns a row for each flag of set, as pflag lists them: the
// shorthand and the name, with the name of its value when it takes one. A
// flag with no shorthand keeps the place of one, so the names line up.
func flagRows(set *pflag.FlagSet) []console.HelpRow {
	var rows []console.HelpRow

	set.VisitAll(func(flag *pflag.Flag) {
		if flag.Hidden {
			return
		}

		name := "    --" + flag.Name
		if flag.Shorthand != "" {
			name = "-" + flag.Shorthand + ", --" + flag.Name
		}

		value, usage := pflag.UnquoteUsage(flag)
		if value != "" {
			name += " " + value
		}

		rows = append(rows, console.HelpRow{Name: name, About: usage})
	})

	return rows
}
