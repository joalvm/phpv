package doctor

import (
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

// print prints the report as blocks in the language of the user, or as the
// document of --json, in English, and fails with console.ErrIncomplete when
// a check found a problem: the report says it all, so no error line follows.
func (c commands) print(report Report) error {
	english, err := i18n.New(i18n.English)
	if err != nil {
		return err
	}

	inEnglish := wording{
		texts:    english,
		describe: console.New(console.Options{Translator: english}).Describe,
		errors:   c.errors,
	}

	if err := c.screen(report); err != nil {
		return err
	}

	if err := c.out.Document(document(report, inEnglish)); err != nil {
		return err
	}

	if report.Problems() > 0 {
		return console.ErrIncomplete
	}

	return nil
}
