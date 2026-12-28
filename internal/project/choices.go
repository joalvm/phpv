package project

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/versions"
)

// PHPStep is what Enter does with a version of the box of PHP of the window of
// phpv sync.
type PHPStep int

const (
	// StepStay goes on with the active PHP, which has its patch already.
	StepStay PHPStep = iota
	// StepUse activates an installed version.
	StepUse
	// StepUpdate updates an installed version and activates it.
	StepUpdate
	// StepInstall installs a published version and activates it.
	StepInstall
)

// PHPChoice is a minor version of the box of PHP of the window of phpv sync.
type PHPChoice struct {
	// Minor is the minor version, like 8.3.
	Minor string

	// Cells are its name, the patch that Enter would leave in use, what is
	// worth saying of it, and what Enter does with it.
	Cells []console.Cell

	// Step is what Enter does with it, Enter the hint that says so, and Done the
	// key of the text that says what was done, whose argument is the patch.
	Step  PHPStep
	Enter console.Text
	Done  string

	// Active marks the active PHP.
	Active bool

	// Refused says why composer install would refuse it, or is zero.
	Refused console.Text
}

// PHPBox is the box of PHP of the window of phpv sync: every version that is
// installed or published, newest first.
type PHPBox struct {
	Choices []PHPChoice

	// Cursor is the choice where the cursor starts.
	Cursor int

	// Count says how many versions meet what the project asks for, or is zero
	// when it asks for no PHP or phpv cannot read what it asks for.
	Count console.Text
}

// choice is a candidate as the box lists it: its row, and the patch that Enter
// would leave in use, when phpv can tell, with whether it meets the project.
type choice struct {
	phpRow

	probe        phpbuild.Version
	probed, fits bool
}

// PHPBox returns the box of PHP for the project of report, with the texts of
// texts: every version that is installed or that releases publishes, which are
// none when downloads.php.net cannot be read. byItself says that the box opens
// by itself, since the PHP of the machine does not meet the project.
func (s *Service) PHPBox(texts *i18n.Translator, report Report, releases []versions.Release, byItself bool) (PHPBox, error) {
	candidates, err := s.candidates(releases)
	if err != nil {
		return PHPBox{}, err
	}

	r := report.rules

	choices := make([]choice, 0, len(candidates))
	for _, c := range candidates {
		choices = append(choices, r.choose(c, report.PHP.Minor))
	}

	slices.SortFunc(choices, func(a, b choice) int { return home.CompareMinor(b.minor, a.minor) })

	meeting := r.noted(choices, report.PHP.Requires)

	box := PHPBox{Cursor: startOf(choices, meeting, r.platform, byItself, report.PHP.Minor)}
	if !r.unreadable {
		box.Count = countOf(texts, report.PHP.Requires, len(r.packages), len(meeting), len(choices))
	}

	for _, c := range choices {
		box.Choices = append(box.Choices, listedChoice(texts, c, report.PHP, r))
	}

	return box, nil
}

// choose returns c as the box lists it. An installed patch that meets the
// project stays; otherwise the newest published one comes, when it meets the
// project; otherwise what the machine or the index has stays, refused.
func (r rules) choose(c candidate, active string) choice {
	ch := choice{phpRow: phpRow{minor: c.minor, support: phpbuild.SupportUnknown, state: phpNotInstalled}}
	if c.published {
		ch.support = c.release.Support
		ch.probe, ch.probed = c.release.Patch, true
	}

	if c.installed {
		ch = r.atHome(ch, c, active)
	}

	if ch.probed {
		ch.patch, ch.fits = ch.probe.String(), r.meets(ch.probe)
	}

	return ch
}

// atHome returns ch for the installed version c: it stays on its patch, unless
// only the newest published one meets the project.
func (r rules) atHome(ch choice, c candidate, active string) choice {
	ch.state = phpInstalled
	if c.minor == active {
		ch.state = phpActive
	}

	brings := c.published && r.meets(c.release.Patch) && (!c.known || !r.meets(c.patch))

	switch {
	case brings:
		ch.state = phpUpdated
	case c.known:
		ch.probe, ch.probed = c.patch, true
	default:
		ch.probed = false
	}

	return ch
}

// noted gives each choice that meets the project its note, and returns their
// rows, newest first. Only a project that asks for a PHP has a lowest one, and
// none is known when phpv cannot read what it asks for.
func (r rules) noted(choices []choice, requires string) []phpRow {
	var rows []phpRow

	var at []int

	for i, c := range choices {
		if c.fits {
			rows, at = append(rows, c.phpRow), append(at, i)
		}
	}

	asks := !r.unreadable && (requires != "" || len(r.packages) > 0)

	for i := range rows {
		rows[i].note = r.noteOf(rows[i], asks && i == len(rows)-1)
		choices[at[i]].note = rows[i].note
	}

	return rows
}

// startOf returns the choice where the cursor starts: among the ones that meet
// the project, as cursorOf says, and without one, the active one or the first.
func startOf(choices []choice, meeting []phpRow, platform *phpbuild.Version, byItself bool, active string) int {
	minor := active
	if len(meeting) > 0 {
		minor = meeting[cursorOf(meeting, platform, byItself)].minor
	}

	return max(slices.IndexFunc(choices, func(c choice) bool { return c.minor == minor }), 0)
}

// countOf returns how many of total versions meet what the project asks for:
// its own constraint, or else what its packages ask for. A project that asks
// for none has no count.
func countOf(texts *i18n.Translator, requires string, packages, meet, total int) console.Text {
	switch {
	case requires != "":
		return console.Text{Key: texts.Plural("project.php_count_meet", meet), Args: []any{meet, total, requires}}
	case packages > 0:
		return console.Text{Key: texts.Plural("project.php_count_meet_packages", meet), Args: []any{meet, total}}
	}

	return console.Text{}
}

// listedChoice returns c as the window lists it. A version that does not meet
// the project says so in place of its note, and why under the box.
func listedChoice(texts *i18n.Translator, c choice, php PHP, r rules) PHPChoice {
	cells := []console.Cell{{Text: texts.Text("project.php_name", c.minor)}, {Text: c.patch}, noteCell(texts, c.note), stateCell(texts, c.state)}
	one := PHPChoice{
		Minor:  c.minor,
		Cells:  cells,
		Step:   stepOf(c.state),
		Enter:  console.Text{Key: enterKeyOf(c.state), Args: []any{c.minor}},
		Done:   doneKeyOf(c.state),
		Active: c.minor == php.Minor,
	}

	if !c.probed || c.fits {
		return one
	}

	note := console.Text{Key: "project.php_note_refused", Args: []any{php.Requires}}
	one.Refused = console.Text{Key: "project.php_refused_line", Args: []any{c.minor, php.Requires}}

	if r.admits(c.probe) {
		note = console.Text{Key: "project.php_note_refused_package"}
		one.Refused = refusedByPackage(c.minor, r.refusing(c.probe)[0])
	}

	one.Cells[2] = console.Cell{Text: texts.Text(note.Key, note.Args...), Tone: console.ToneBad}

	return one
}

// noteCell returns the cell of a note, in the warning tone, or an empty one.
func noteCell(texts *i18n.Translator, note string) console.Cell {
	if note == "" {
		return console.Cell{}
	}

	return console.Cell{Text: texts.Text("project.php_note_" + note), Tone: console.ToneWarning}
}

// stateCell returns the cell that says what Enter does with a version.
func stateCell(texts *i18n.Translator, state phpState) console.Cell {
	switch state {
	case phpActive:
		return console.Cell{Text: texts.Text("console.state_active"), Tone: console.ToneGood}
	case phpInstalled:
		return console.Cell{Text: texts.Text("project.php_state_installed"), Tone: console.ToneAccent}
	case phpUpdated:
		return console.Cell{Text: texts.Text("project.php_state_updated"), Tone: console.ToneFaint}
	case phpNotInstalled:
	}

	return console.Cell{Text: texts.Text("project.php_state_not_installed"), Tone: console.ToneFaint}
}

// enterKeyOf returns the key of the hint of Enter on a version.
func enterKeyOf(state phpState) string {
	switch state {
	case phpActive:
		return "project.php_enter_stay"
	case phpUpdated:
		return "project.php_enter_update"
	case phpNotInstalled:
		return "project.php_enter_install"
	case phpInstalled:
	}

	return "project.php_enter_use"
}

// refusedByPackage returns the line that says that the package of first refuses
// the version minor, with its constraint.
func refusedByPackage(minor string, first Refusal) console.Text {
	if first.Conflicts != "" {
		return console.Text{Key: "project.php_refused_conflict_line", Args: []any{first.Package, first.Conflicts, minor}}
	}

	return console.Text{Key: "project.php_refused_package_line", Args: []any{first.Package, first.Requires, minor}}
}

// stepOf returns what Enter does with a version in state.
func stepOf(state phpState) PHPStep {
	switch state {
	case phpInstalled:
		return StepUse
	case phpUpdated:
		return StepUpdate
	case phpNotInstalled:
		return StepInstall
	case phpActive:
	}

	return StepStay
}
