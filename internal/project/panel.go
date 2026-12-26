package project

import (
	"context"
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/picker"
	"github.com/joalvm/phpv/internal/versions"
)

// Panel is what the tab of the project of the full screen takes from phpv sync:
// the same lines, the same boxes and the same writes, which the screen draws
// and runs in its own program in place of the command. A Panel prints on out,
// and holds nothing that changes: the screen makes one for each thing that it
// runs.
type Panel struct {
	c   commands
	s   *Service
	dir string
}

// NewPanel returns the panel of the project in dir. Its texts come from texts,
// what it prints goes to out, and changer changes the PHP of the machine when
// the user chooses another one.
func NewPanel(texts *i18n.Translator, out *console.Console, s *Service, changer versions.Changer, dir string) Panel {
	return Panel{c: commands{texts: texts, out: out, changer: changer}, s: s, dir: dir}
}

// Header prints the lines that the command prints under the name of the
// project, and why the PHP does not meet it, when it does not.
func (p Panel) Header(report Report) error {
	if err := p.c.printLeaders(report, ""); err != nil {
		return err
	}

	return p.c.warnProject(report)
}

// Left is where the user left the box of extensions: the extension of the
// cursor and the ones marked, by name, and the order of its rows, so a box over
// a new reading of the project keeps them. The zero Left is a box that was not
// touched.
type Left struct {
	Cursor string
	Marked []string
	Order  []string
}

// Left returns where the user left box, which is the box of Extensions of
// report.
func (r Report) Left(box picker.Box) Left {
	rows := r.rows()
	if len(rows) == 0 {
		return Left{}
	}

	left := Left{Cursor: rows[box.Cursor()].Name}
	for _, i := range box.Marked() {
		left.Marked = append(left.Marked, rows[i].Name)
	}

	for _, row := range rows {
		left.Order = append(left.Order, row.Name)
	}

	return left
}

// Unmarked returns the names of the pending extensions that the user left out
// of box, the box of Extensions of report: what Apply leaves as it is.
func (r Report) Unmarked(box picker.Box) []string {
	return chosenPlan(r, picker.Result{Rows: box.Marked()}).unmarked
}

// result returns where l left the box over the rows of report, for the box of
// the command, or nil when the user did not touch it. A name that the report
// has no more is the first row.
func (l Left) result(report Report) *picker.Result {
	if l.Cursor == "" {
		return nil
	}

	rows := report.rows()
	left := picker.Result{Cursor: max(0, slices.IndexFunc(rows, func(row Extension) bool { return row.Name == l.Cursor }))}

	for i, row := range rows {
		if slices.Contains(l.Marked, row.Name) {
			left.Rows = append(left.Rows, i)
		}
	}

	return &left
}

// Extensions returns the box of the extensions that the project asks for,
// which is the one of the command with the title of the tab. The cursor and the
// marks are the ones that left says, and every pending extension is marked when
// it is the zero Left.
func (p Panel) Extensions(report Report, color bool, left Left) picker.Box {
	opts := p.c.boxOptions(&session{report: report}, left.result(report), console.Terminal{Color: color})
	opts.Question = p.c.texts.Text("project.box_title")

	return picker.NewSeveral(opts)
}

// ChangeHint returns the hint of the key that opens the choice of PHP.
func (p Panel) ChangeHint() string {
	return p.c.texts.Text("project.box_change_php")
}

// Apply turns on the pending extensions of report in the global configuration,
// except the ones of unmarked, as phpv sync does with force as --force says, and
// prints what it did, in this order: the extensions that it turned on, the ones
// that a version skips, and the ones that PHP could not load, which the others
// do not wait for. When PHP loads none, those are all that it prints of them,
// and it returns console.ErrIncomplete after them, as the command does. A
// php.ini that could not be replaced is returned after what was done is
// printed.
func (p Panel) Apply(ctx context.Context, report Report, unmarked []string, force bool) error {
	request := report.SyncRequest(unmarked)
	request.Force = force

	result, err := p.s.ini.SyncExtensions(ctx, request)
	if err != nil && !renamed(err) {
		return err
	}

	if printErr := p.printWritten(report, result, err); printErr != nil {
		return printErr
	}

	if printErr := p.printAfter(ctx, report, result); printErr != nil {
		return printErr
	}

	if err == nil && len(result.NotLoaded) > 0 {
		return console.ErrIncomplete
	}

	return err
}

// printWritten prints what the sync of result wrote, which failed tells apart
// from a sync that only loaded nothing: the extensions that it turned on, and
// where it kept the php.ini that it replaced.
func (p Panel) printWritten(report Report, result phpini.SyncResult, failed error) error {
	if len(turnedOn(result)) > 0 || failed == nil && len(result.NotLoaded) == 0 {
		if err := p.printTurnedOn(report, result); err != nil {
			return err
		}
	}

	return phpini.PrintBackups(p.c.out, result.BackupNames())
}

// printAfter prints what the sync of result left undone, and then what the PHP
// does not meet of the requirements of report that it could not judge before.
func (p Panel) printAfter(ctx context.Context, report Report, result phpini.SyncResult) error {
	if err := p.printLeftOut(result); err != nil {
		return err
	}

	return p.c.recheck(ctx, &session{s: p.s, report: report})
}

// printLeftOut prints what the sync of result left undone: the extensions that
// a version skips, and the ones that PHP could not load.
func (p Panel) printLeftOut(result phpini.SyncResult) error {
	if err := p.c.printSkipped(result); err != nil {
		return err
	}

	return p.c.printNotLoaded(result.NotLoaded)
}
