package doctor

import (
	"github.com/joalvm/phpv/internal/console"
)

// section is a title of the report and the checks under it, by id.
type section struct {
	titleKey string
	ids      []string
}

// sections returns the sections of the report, in the order a terminal shows
// them. Every check of Run is in one.
func sections() []section {
	return []section{
		{titleKey: "doctor.section_terminal", ids: []string{"php_in_path", "composer_in_path", "launcher"}},
		{titleKey: "doctor.section_machine", ids: []string{"vc_runtime", "home_access"}},
		{titleKey: "doctor.section_php_ini", ids: []string{"php_ini_read", "php_ini_edited"}},
		{titleKey: "doctor.section_project", ids: []string{"project_extensions"}},
	}
}

// screen prints the report for a terminal: a line for each check below the
// title of its section, and then either the count of its problems, each with
// what to do, or the block that says all is fine. Under --json it prints
// nothing.
func (c commands) screen(report Report) error {
	if err := c.out.Topic(console.BadgeDoctor, "doctor.title"); err != nil {
		return err
	}

	var problems []Result

	for _, section := range sections() {
		if err := c.out.Section(section.titleKey); err != nil {
			return err
		}

		for _, id := range section.ids {
			result, found := report.result(id)
			if !found {
				continue
			}

			if err := c.out.Leader(c.leader(result)); err != nil {
				return err
			}

			if result.Status == StatusProblem {
				problems = append(problems, result)
			}
		}
	}

	return c.ending(problems)
}

// ending prints what closes the report: the count of the problems and the
// finding of each, or the block that says that all is fine.
func (c commands) ending(problems []Result) error {
	if len(problems) == 0 {
		return c.out.Done("doctor.all_fine")
	}

	if err := c.out.Tally(c.texts.Plural("doctor.problems", len(problems)), len(problems)); err != nil {
		return err
	}

	for _, problem := range problems {
		if err := c.out.Finding(c.finding(problem)); err != nil {
			return err
		}
	}

	return nil
}

// leader returns the line of a check: its name, its datum in faint text, and
// the state of its result.
func (c commands) leader(r Result) console.Leader {
	state := map[Status]console.State{
		StatusOK:      console.OK(),
		StatusProblem: console.Problem(),
		StatusSkipped: console.Skipped(),
	}

	return console.Leader{
		Label: console.Text{Key: "doctor.label_" + r.ID},
		Datum: []console.Piece{{Text: shown(r.Datum), Tone: console.ToneFaint}},
		State: state[r.Status],
	}
}

// finding returns what a terminal says of a problem: its title, what was
// found, and what to do. A check that could not run says the message and the
// hint of its error.
func (c commands) finding(r Result) console.Finding {
	if r.Err != nil {
		return c.failedFinding(r)
	}

	found, steps := r.Message, []Text{r.Hint}
	if r.Found.Key != "" {
		found = r.Found
	}

	if len(r.Steps) > 0 {
		steps = r.Steps
	}

	finding := console.Finding{Title: shown(r.Title), Found: shown(found)}
	for _, step := range steps {
		finding.Fix = append(finding.Fix, shown(step))
	}

	return finding
}

// failedFinding returns the finding of a check that could not run.
func (c commands) failedFinding(r Result) console.Finding {
	title := console.Text{Key: "doctor.check_failed_title", Args: []any{console.Text{Key: "doctor.label_" + r.ID}}}

	return console.FindingOf(title, r.Err, c.errors)
}

// shown returns text as the console words it.
func shown(text Text) console.Text {
	return console.Text{Key: text.Key, Args: text.Args}
}

// result returns the result of the check id, and whether the report has it.
func (r Report) result(id string) (Result, bool) {
	for _, check := range r.Checks {
		if check.ID == id {
			return check, true
		}
	}

	return Result{}, false
}
