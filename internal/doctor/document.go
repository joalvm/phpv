package doctor

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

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

// say returns text in the language of w, with the arguments that are texts
// themselves worded first.
func (w wording) say(text Text) string {
	args := slices.Clone(text.Args)
	for i, arg := range args {
		if inner, ok := arg.(Text); ok {
			args[i] = w.say(inner)
		}
	}

	return w.texts.Text(text.Key, args...)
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
