package phpini

import (
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// markSet is the mark before a value that the user set.
const markSet = "■"

// printSettings prints what phpv ini list says of list: the rows whose name
// holds filter, in any case, or list with those rows as its document with
// --json.
func (c commands) printSettings(list SettingList, filter string) error {
	if len(list.Versions) == 0 {
		if err := c.out.Topic(console.BadgeSettings, "phpini.ini_list_empty"); err != nil {
			return err
		}

		return c.out.Document(list)
	}

	total := len(list.Settings)
	lower := strings.ToLower(filter)
	list.Settings = slices.DeleteFunc(list.Settings, func(row SettingValues) bool {
		return !strings.Contains(strings.ToLower(row.Directive), lower)
	})

	if err := c.settingsTitle(len(list.Settings), total, filter); err != nil {
		return err
	}

	if err := c.settingsTable(list); err != nil {
		return err
	}

	if err := c.warnNotices(list.Notices); err != nil {
		return err
	}

	if err := c.out.Detail("phpini.ini_list_change"); err != nil {
		return err
	}

	return c.out.Document(list)
}

// settingsTitle prints the topic of phpv ini list: how many rows it lists,
// or, with a filter, how many of total hold it.
func (c commands) settingsTitle(count, total int, filter string) error {
	if filter == "" {
		return c.out.Topic(console.BadgeSettings, c.texts.Plural("phpini.ini_list_title", count), count)
	}

	return c.out.Topic(console.BadgeSettings, c.texts.Plural("phpini.ini_list_matching", count), count, total, filter)
}

// settingsTable prints the table of the rows of list, when it has any, and
// what its mark means when one shows.
func (c commands) settingsTable(list SettingList) error {
	if len(list.Settings) == 0 {
		return nil
	}

	if err := c.out.Table(c.settingRows(list)); err != nil {
		return err
	}

	if !slices.ContainsFunc(list.Settings, setByTheUser) {
		return nil
	}

	return c.out.Legend("phpini.ini_list_marked", console.Toned{Text: markSet, Tone: console.ToneAccent})
}

// setByTheUser reports whether the user set the directive of row in one of
// its versions.
func setByTheUser(row SettingValues) bool {
	for _, by := range row.SetBy {
		if by != SettingFromBase {
			return true
		}
	}

	return false
}

// settingRows returns list as the table that phpv ini list prints: the
// header, then a row for each directive, with a column for each version.
func (c commands) settingRows(list SettingList) [][]console.Cell {
	header := []console.Cell{{Text: c.texts.Text("phpini.header_directive")}}
	for _, version := range list.Versions {
		header = append(header, console.Cell{Text: version})
	}

	rows := [][]console.Cell{header}

	for _, row := range list.Settings {
		cells := []console.Cell{{Text: row.Directive}}

		for _, version := range list.Versions {
			cells = append(cells, c.valueCell(row.Values[version], row.SetBy[version]))
		}

		rows = append(rows, cells)
	}

	return rows
}

// valueCell returns the cell of value, which is nil when the PHP does not
// know the directive, and setBy says who set it. The empty value reads as "",
// faint. A value that the user set follows the mark, in strong text.
func (c commands) valueCell(value *string, setBy string) console.Cell {
	text, tone := "", console.TonePlain

	switch {
	case value == nil:
		text, tone = c.texts.Text("phpini.load_absent"), console.ToneFaint
	case *value == "":
		text, tone = `""`, console.ToneFaint
	default:
		text = *value
	}

	if setBy == SettingFromBase {
		return console.Cell{Text: text, Tone: tone}
	}

	if value != nil {
		tone = console.ToneStrong
	}

	return console.Cell{Text: markSet, Tone: console.ToneAccent, Rest: []console.Toned{{Text: " "}, {Text: text, Tone: tone}}}
}
