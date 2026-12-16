package app

import (
	"cmp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// helpEntry is a line of the help of phpv: the commands it names, side by
// side, and its text.
type helpEntry struct {
	names []string

	// aboutKey is the text of the line, when it is not the short text of the
	// first command.
	aboutKey string
}

// helpGroup is a title of the help of phpv and the lines under it.
type helpGroup struct {
	titleKey string
	entries  []helpEntry
}

// helpGroups returns the groups of the help of phpv, in the order it prints
// them. phpv sync has its line before the command exists, as the design of
// the help draws it.
func helpGroups() []helpGroup {
	return []helpGroup{
		{titleKey: "app.group_project", entries: []helpEntry{{names: []string{"sync"}, aboutKey: "app.help_sync"}}},
		{titleKey: "app.group_versions", entries: []helpEntry{
			{names: []string{"list"}}, {names: []string{"install"}}, {names: []string{"use"}},
			{names: []string{"update"}}, {names: []string{"uninstall"}},
		}},
		{titleKey: "app.group_configuration", entries: []helpEntry{
			{names: []string{"config"}}, {names: []string{"ext", "ini"}, aboutKey: "app.help_ext_ini"},
		}},
		{titleKey: "app.group_machine", entries: []helpEntry{
			{names: []string{"doctor"}}, {names: []string{"setup"}}, {names: []string{"self-update"}},
		}},
	}
}

// unlistedCommands are the commands that the help of phpv does not list,
// though they work: their own help says what they are.
func unlistedCommands() []string {
	return []string{"current", "composer", "completion"}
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
// flags, and the flags that every command takes.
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
// one line, and its commands in the groups of helpGroups.
func rootHelp(root *cobra.Command, texts *i18n.Translator, version string) console.Help {
	commands := make(map[string]string)

	for _, cmd := range root.Commands() {
		commands[cmd.Name()] = cmd.Short
	}

	help := console.Help{
		Head: []console.HelpSpan{
			{Text: root.Name(), Tone: console.ToneStrong},
			{Text: " "},
			{Text: version, Tone: console.ToneGood},
			{Text: "   " + root.Short},
		},
		Foot: texts.Text("app.more_help", root.Name()+" sync"),
	}

	for _, group := range helpGroups() {
		section := console.HelpSection{Title: texts.Text(group.titleKey)}

		for _, entry := range group.entries {
			about := commands[entry.names[0]]
			if entry.aboutKey != "" {
				about = texts.Text(entry.aboutKey)
			}

			section.Rows = append(section.Rows, console.HelpRow{Name: strings.Join(entry.names, "  "), About: about})
		}

		help.Sections = append(help.Sections, section)
	}

	return help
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
