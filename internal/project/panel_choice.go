package project

import (
	"context"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/picker"
)

// Choice is the choice of PHP that a screen offers: the versions that meet the
// project, as phpv sync lists them.
type Choice struct {
	c        commands
	php      PHP
	choice   phpChoice
	byItself bool
}

// Offer returns the versions that the user can choose from, and whether there
// is any. It says on the console of the panel what the command says when there
// is none, or when the list of the published versions cannot be read, which
// reads the network. byItself says that the choice opens by itself, since the
// PHP does not meet the project, and not because the user asked for it.
func (p Panel) Offer(ctx context.Context, report Report, byItself bool) (Choice, bool, error) {
	choice, offered, err := p.c.offerPHP(ctx, &session{s: p.s, dir: p.dir, report: report}, byItself)

	return Choice{c: p.c, php: report.PHP, choice: choice, byItself: byItself}, offered, err
}

// Box returns the box of the choice, with the cursor where the command puts it.
func (c Choice) Box(color bool) picker.Box {
	return picker.NewOne(c.c.phpOptions(c.php, c.choice, c.byItself, console.Terminal{Color: color}))
}

// Leave returns the hint of esc, which goes back to the extensions, or goes on
// with the PHP that the machine has, and nothing when there is none: esc then
// does nothing.
func (c Choice) Leave() string {
	return c.c.phpLeave(c.php, c.byItself)
}

// Minor returns the minor version of row i of the box, like 8.3.
func (c Choice) Minor(i int) string {
	return c.choice.rows[i].minor
}

// Active reports whether row i of the box is the active PHP, which Enter goes
// on with and changes nothing.
func (c Choice) Active(i int) bool {
	return c.choice.rows[i].state == phpActive
}

// Change installs or updates the version of row i of choice, and activates it,
// as phpv install, phpv update and phpv use do, and says it.
func (p Panel) Change(ctx context.Context, choice Choice, i int) error {
	row := choice.choice.rows[i]
	sess := &session{s: p.s, dir: p.dir}

	if err := p.c.switchPHP(ctx, sess, row); err != nil {
		return err
	}

	return p.c.printChanged(sess.report, row)
}

// printTurnedOn prints what the sync turned on: the extensions of the layer, as
// one sentence, or why none is when another phpv turned them on first.
func (p Panel) printTurnedOn(report Report, result phpini.SyncResult) error {
	turned := turnedOn(result)
	if len(turned) == 0 {
		return p.c.printNothingTurnedOn(report, result)
	}

	return p.c.out.Done(p.c.texts.Plural("project.applied", len(turned)), console.Names(turned))
}
