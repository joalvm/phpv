package syncwindow

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/screen/config"
)

// asked returns the extensions that the project of report asks for, as the tab
// Extensions lists them: the ones that a setting turns on are marked, and each
// one that needs a look says why.
func asked(texts *i18n.Translator, report project.Report) []config.Asked {
	listed := project.Listed(texts, report)
	rows := make([]config.Asked, len(listed))

	for i, one := range listed {
		rows[i] = config.Asked{
			Name:    one.Name,
			By:      one.AskedBy,
			Text:    texts.Text("screen.sync_asked_text", one.Detail),
			Propose: one.State == project.Pending,
			Refusal: one.Refusal,
		}

		switch {
		case one.Word.Text != "":
			rows[i].Mark, rows[i].Word = console.Cell{Text: "!", Tone: console.ToneWarning}, one.Word
		case one.State == project.Pending && one.Layer == phpini.ExtensionOn:
			// The settings turn it on already, and the php.ini, late, does not
			// load it yet: no change waits for it, and PHP loads it once the
			// php.ini is written again.
			rows[i].Mark = console.Cell{Text: "■", Tone: console.ToneAccent}
			rows[i].Word = console.Cell{Text: texts.Text("screen.config_turns_on"), Tone: console.ToneGood}
		}
	}

	return rows
}
