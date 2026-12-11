package app

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/i18n"
)

// doubleClickDisplay is how long the text of a double click stays on the
// console that Explorer opened, before it closes.
const doubleClickDisplay = 5 * time.Second

// explainDoubleClick gives cobra the text to show, in the user's language,
// when Explorer starts phpv.exe. cobra detects that start itself, prints the
// text, waits for doubleClickDisplay and exits, before any command runs:
// phpv never runs a command, phpv setup included, on a double click. The
// text ends with the line break that cobra does not add.
func explainDoubleClick(translator *i18n.Translator) {
	cobra.MousetrapHelpText = translator.Text("app.mousetrap") + "\n"
	cobra.MousetrapDisplayDuration = doubleClickDisplay
}
