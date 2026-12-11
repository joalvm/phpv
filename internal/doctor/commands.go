package doctor

import (
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// Name is the name of the command of the feature. phpv doctor only reads, so
// the app runs nothing that writes before it.
const Name = "doctor"

// commands builds the cobra commands of the feature.
type commands struct {
	texts *i18n.Translator
	out   *console.Console

	// service builds the Service when the command runs.
	service func() (*Service, error)

	// errors maps the errors of every feature, so a check that cannot run is
	// worded as any command words its error.
	errors console.Table
}

// Commands returns phpv doctor, with its texts from texts and its report
// printed through out. service builds the Service when the command runs,
// not before, so the help of phpv needs no phpv folder. errors is the table
// that words the error of a check that cannot run.
func Commands(texts *i18n.Translator, out *console.Console, service func() (*Service, error), errors console.Table) []*cobra.Command {
	c := commands{texts: texts, out: out, service: service, errors: errors}

	return []*cobra.Command{c.doctor()}
}

func (c commands) doctor() *cobra.Command {
	return &cobra.Command{
		Use:   Name,
		Short: c.texts.Text("doctor.doctor_short"),
		Long:  c.texts.Text("doctor.doctor_long"),
		Args: func(cmd *cobra.Command, args []string) error {
			return console.ExactArguments(cmd.CommandPath(), 0, len(args))
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := c.service()
			if err != nil {
				return err
			}

			return c.print(s.Run(cmd.Context()))
		},
	}
}

// print prints the report as lines in the language of the user, or as the
// document of --json, in English, and fails with console.ErrIncomplete when
// a check found a problem: the report says it all, so no error line follows.
func (c commands) print(report Report) error {
	english, err := i18n.New(i18n.English)
	if err != nil {
		return err
	}

	words := wording{texts: c.texts, describe: c.out.Describe, errors: c.errors}
	inEnglish := wording{
		texts:    english,
		describe: console.New(console.Options{Translator: english}).Describe,
		errors:   c.errors,
	}

	if err := c.out.Print(c.lines(report, words), document(report, inEnglish)); err != nil {
		return err
	}

	if report.Problems() > 0 {
		return console.ErrIncomplete
	}

	return nil
}

// wording turns the texts of a result into words of one language.
type wording struct {
	texts    *i18n.Translator
	describe func(err error, table console.Table) (message, hint string)
	errors   console.Table
}

// message returns what the check found, or why it was skipped, or the
// message of the error that stopped it.
func (w wording) message(r Result) string {
	if r.Err != nil {
		message, _ := w.describe(r.Err, w.errors)

		return message
	}

	return w.say(r.Message)
}

// hint returns how to fix a problem, or an empty text for any other result.
func (w wording) hint(r Result) string {
	if r.Status != StatusProblem {
		return ""
	}

	if r.Err != nil {
		_, hint := w.describe(r.Err, w.errors)

		return hint
	}

	return w.say(r.Hint)
}

// say returns text in the language of w.
func (w wording) say(text Text) string {
	return w.texts.Text(text.Key, text.Args...)
}

// lines returns the report as one line per check: the status word, padded
// to the longest word of the language, and the message. A problem adds its
// hint on the next line, under the message. Each text ends with a period.
func (c commands) lines(report Report, w wording) string {
	words := map[Status]console.Cell{
		StatusOK:      {Text: c.texts.Text("doctor.ok"), Tone: console.ToneGood},
		StatusProblem: {Text: c.texts.Text("doctor.problem"), Tone: console.ToneBad},
		StatusSkipped: {Text: c.texts.Text("doctor.skipped"), Tone: console.ToneFaint},
	}

	width := 0
	for _, word := range words {
		width = max(width, utf8.RuneCountInString(word.Text))
	}

	rows := make([][]console.Cell, 0, len(report.Checks))

	for _, check := range report.Checks {
		status := words[check.Status]
		status.Text += strings.Repeat(" ", width-utf8.RuneCountInString(status.Text))

		rows = append(rows, []console.Cell{status, {Text: sentence(w.message(check))}})

		if hint := w.hint(check); hint != "" {
			rows = append(rows, []console.Cell{{}, {Text: sentence(hint)}})
		}
	}

	return c.out.Grid(rows)
}

// sentence ends text with a period.
func sentence(text string) string {
	return text + "."
}

// checkDocument is one check in the --json document.
type checkDocument struct {
	ID      string   `json:"id"`
	Status  Status   `json:"status"`
	Message string   `json:"message"`
	Hint    string   `json:"hint"`
	Items   []string `json:"items"`
}

// reportDocument is the --json output of phpv doctor.
type reportDocument struct {
	Checks   []checkDocument `json:"checks"`
	Problems int             `json:"problems"`
}

// document returns the report as the document of --json, worded by w.
func document(report Report, w wording) reportDocument {
	checks := make([]checkDocument, 0, len(report.Checks))

	for _, check := range report.Checks {
		items := []string{}
		if check.Status == StatusProblem {
			items = append(items, check.Items...)
		}

		checks = append(checks, checkDocument{
			ID: check.ID, Status: check.Status, Message: w.message(check), Hint: w.hint(check), Items: items,
		})
	}

	return reportDocument{Checks: checks, Problems: report.Problems()}
}
