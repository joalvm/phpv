package doctor

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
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
		{titleKey: "doctor.section_machine", ids: []string{"versions", "vc_runtime", "home_access"}},
		{titleKey: "doctor.section_php_ini", ids: []string{"php_ini_read", "php_ini_current", "php_ini_edited"}},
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

	problems, err := c.sections(report)
	if err != nil {
		return err
	}

	return c.ending(problems)
}

// Screen prints on out what the tab of diagnosis of the full screen shows of
// report: the sections that phpv doctor prints, with the same lines, and
// then a way out for each problem, or the block that says all is fine. A way
// out names the tab that solves the problem, or the command that does, and
// the tab fixes nothing itself.
func Screen(out *console.Console, texts *i18n.Translator, errors console.Table, report Report) error {
	c := commands{texts: texts, out: out, errors: errors}

	problems, err := c.sections(report)
	if err != nil {
		return err
	}

	return c.ways(problems)
}

// sections prints the title of each section of the report and a line for
// each of its checks, and returns the checks that found a problem, in order.
func (c commands) sections(report Report) ([]Result, error) {
	var problems []Result

	for _, section := range sections() {
		if err := c.out.Section(section.titleKey); err != nil {
			return nil, err
		}

		for _, id := range section.ids {
			result, found := report.result(id)
			if !found {
				continue
			}

			if err := c.out.Leader(c.leader(result)); err != nil {
				return nil, err
			}

			if result.Status == StatusProblem {
				problems = append(problems, result)
			}
		}
	}

	return problems, nil
}

// ways prints what closes the report of the full screen: a way out for each
// problem, or the block that says all is fine.
func (c commands) ways(problems []Result) error {
	if len(problems) == 0 {
		return c.out.Done("doctor.all_fine")
	}

	for _, problem := range problems {
		if err := c.out.Way(c.wayOut(problem)...); err != nil {
			return err
		}
	}

	return nil
}

// wayOut returns what to do about a problem on the full screen: the ways that
// the tabs give, or else its steps or its hint, as a command words them. A
// check that could not run says the message and the hint of its error, and
// one that phpv did not expect, the command that shows its cause.
func (c commands) wayOut(r Result) []console.Text {
	if r.Err != nil {
		finding := c.failedFinding(r)
		if console.Unexpected(r.Err, c.errors) {
			finding.Fix = []console.Text{{Key: "doctor.way_unexpected"}}
		}

		return append([]console.Text{finding.Found}, finding.Fix...)
	}

	steps := r.Ways
	if len(steps) == 0 {
		steps = r.Steps
	}

	if len(steps) == 0 {
		steps = []Text{r.Hint}
	}

	texts := make([]console.Text, len(steps))
	for i, step := range steps {
		texts[i] = c.shown(step)
	}

	return texts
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

		if problem.Err != nil {
			c.out.Trace("error chain: %v", problem.Err)
		}
	}

	return nil
}

// leader returns the line of a check: its name, its datum in faint text, and
// the state of its result. The datum that counts takes the place of the one
// that names when the names do not fit in the line.
func (c commands) leader(r Result) console.Leader {
	state := map[Status]console.State{
		StatusOK:      console.OK(),
		StatusProblem: console.Problem(),
		StatusSkipped: console.Skipped(),
	}

	line := console.Leader{
		Label: console.Text{Key: "doctor.label_" + r.ID},
		Datum: []console.Piece{{Text: c.shown(r.Datum), Tone: console.ToneFaint}},
		State: state[r.Status],
	}

	if r.Short.Key != "" && !c.out.LeaderFits(line) {
		line.Datum[0].Text = c.shown(r.Short)
	}

	return line
}

// finding returns what a terminal says of a problem: its title, what was
// found, and what to do. A check that could not run says the message and the
// hint of its error.
func (c commands) finding(r Result) console.Finding {
	if r.Err != nil {
		return c.failedFinding(r)
	}

	steps := r.Steps
	if len(steps) == 0 {
		steps = []Text{r.Hint}
	}

	finding := console.Finding{Title: c.shown(r.Title), Found: c.shown(r.Found)}
	for _, step := range steps {
		finding.Fix = append(finding.Fix, c.shown(step))
	}

	return finding
}

// failedFinding returns the finding of a check that could not run.
func (c commands) failedFinding(r Result) console.Finding {
	title := console.Text{Key: "doctor.check_failed_title", Args: []any{console.Text{Key: "doctor.label_" + r.ID}}}

	return console.FindingOf(title, r.Err, c.errors)
}

// shown returns text as the console words it: a text that counts, in the form
// that fits its number, and the arguments that are texts themselves, shown in
// the same way.
func (c commands) shown(text Text) console.Text {
	if text.Counted {
		text.Key = c.texts.Plural(text.Key, text.Count)
	}

	args := slices.Clone(text.Args)
	for i, arg := range args {
		if inner, ok := arg.(Text); ok {
			args[i] = c.shown(inner)
		}
	}

	return console.Text{Key: text.Key, Args: args}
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
