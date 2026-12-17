package picker

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// words returns the translator of a language, with its real texts.
func words(t *testing.T, lang i18n.Lang) *i18n.Translator {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatalf("i18n.New(%q) failed: %v", lang, err)
	}

	return translator
}

// sample returns a box that terminal.md draws, from testdata, without its
// last line break.
func sample(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read testdata/%s: %v", name, err)
	}

	return strings.TrimSuffix(string(data), "\n")
}

// cells returns plain cells for texts.
func cells(texts ...string) []console.Cell {
	row := make([]console.Cell, len(texts))
	for i, text := range texts {
		row[i] = console.Cell{Text: text}
	}

	return row
}

// phpBox is the box of "Choosing PHP" in terminal.md.
func phpBox(t *testing.T) Options {
	t.Helper()

	return Options{
		Question: "Which PHP do you use in this project?",
		Rows: []Row{
			{Cells: cells("PHP 8.6", "8.6.0", "", "will be installed")},
			{Cells: cells("PHP 8.5", "8.5.13", "", "ACTIVE"), Mark: MarkThere},
			{Cells: cells("PHP 8.4", "8.4.28", "", "installed")},
			{Cells: cells("PHP 8.3", "8.3.37", "the lowest it asks for", "will be installed")},
		},
		Widths: []int{10, 9, 23, 22},
		Start:  3,
		Bottom: func(State) string { return "4 versions meet ^8.3" },
		Enter:  func(State) string { return "enter use it" },

		Translator: words(t, i18n.English),
	}
}

// extensionsBox is the box of "Choosing extensions" in terminal.md.
func extensionsBox(t *testing.T) Options {
	t.Helper()

	return Options{
		Question: "Which extensions do I turn on?",
		Header:   cells("extension", "asked for by", "global", "on apply"),
		Rows: []Row{
			{
				Cells:  cells("gd", "phpoffice/phpspreadsheet, +1", "off", "turns on"),
				Detail: func(int) string { return "gd: asked for by phpoffice/phpspreadsheet and intervention/image" },
				Marked: true,
			},
			{Cells: cells("intl", "composer.json", "off", "turns on"), Marked: true},
			{Cells: cells("mbstring", "laravel/framework, +6", "on", "active"), Mark: MarkThere},
			{Cells: cells("redis", "composer.json", "missing", "is in PECL"), Mark: MarkWarning},
		},
		Widths: []int{12, 31, 7, 14},
		Bottom: func(state State) string { return fmt.Sprintf("%d marked", state.Marked) },
		Enter:  func(state State) string { return fmt.Sprintf("enter turn on %d", state.Marked) },

		ExtraKey:   "v",
		ExtraHint:  "v change PHP",
		Translator: words(t, i18n.English),
	}
}

// manyRows returns n free rows of two cells, named row 1, row 2 and so on.
func manyRows(n int) []Row {
	rows := make([]Row, n)
	for i := range rows {
		rows[i] = Row{Cells: cells(fmt.Sprintf("row %d", i+1), fmt.Sprintf("detail of %d", i+1))}
	}

	return rows
}

// press returns the message of a key, as Bubble Tea parses it from the
// bytes of the terminal.
func press(name string) tea.KeyPressMsg {
	named := map[string]tea.KeyPressMsg{
		"esc":    {Code: tea.KeyEscape},
		"enter":  {Code: tea.KeyEnter},
		"space":  {Code: tea.KeySpace, Text: " "},
		"tab":    {Code: tea.KeyTab},
		"up":     {Code: tea.KeyUp},
		"down":   {Code: tea.KeyDown},
		"left":   {Code: tea.KeyLeft},
		"right":  {Code: tea.KeyRight},
		"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
	}

	if msg, found := named[name]; found {
		return msg
	}

	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

// play sends the keys, one by one, to m, and returns the last command.
func play(m *model, keys ...string) tea.Cmd {
	var cmd tea.Cmd

	for _, name := range keys {
		_, cmd = m.Update(press(name))
	}

	return cmd
}

// repeat returns the key n times.
func repeat(name string, n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = name
	}

	return keys
}
