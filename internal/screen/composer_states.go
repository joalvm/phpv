package screen

import (
	"context"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/window"
)

// fewestComposerLines is the fewest lines that the warning of an old PHP leaves
// the list: the search, the names of the columns and three rows.
const fewestComposerLines = 5

// statesMsg is what asking Composer for new versions returns, and the number
// of the read that asked.
type statesMsg struct {
	read   int
	states []composer.GlobalState
	err    error
}

// composerStates is what the tab knows of new versions of the global packages,
// which Composer takes seconds to tell, so the tab asks after it shows what the
// disk holds.
type composerStates struct {
	background

	// found holds what Composer said of each package, by its name, and
	// answered is true once it answered, whatever it said.
	found    map[string]composer.GlobalState
	answered bool

	// warned is true once the screen said that Composer could not tell, which
	// it says once.
	warned bool
}

// abandon drops what the tab reads and what Composer said of new versions,
// which a change may have left behind, so both are read again.
func (t *composerTab) abandon() {
	t.background.abandon()
	t.states.abandon()
	t.states.found, t.states.answered = nil, false
}

// startStates asks Composer for new versions of the global packages, once the
// tab shows what it read from the disk, when there is something to ask.
func (m Model) startStates() (Model, tea.Cmd) {
	tab := m.composer
	ready := tab.loaded && !tab.reading && !tab.stale

	if !ready || !tab.status.Installed || len(tab.packages) == 0 || !tab.states.due() {
		return m, nil
	}

	ctx := m.composer.states.begin(m.ctx)

	return m, tea.Batch(m.composer.spinner.Tick, m.readStates(ctx, m.composer.states.read))
}

// readStates asks Composer for new versions of the global packages.
func (m Model) readStates(ctx context.Context, read int) tea.Cmd {
	return func() tea.Msg {
		states, err := m.opts.Composer.GlobalStates(ctx)

		return statesMsg{read: read, states: states, err: err}
	}
}

// gotStates takes what Composer said, unless a newer change left the read
// behind. Without an answer the states stay empty, and a message says why, once.
func (m Model) gotStates(msg statesMsg) Model {
	if !m.composer.states.ends(msg.read) {
		return m
	}

	found := make(map[string]composer.GlobalState, len(msg.states))
	for _, state := range msg.states {
		found[state.Name] = state
	}

	m.composer.states.found, m.composer.states.answered = found, true

	if msg.err == nil || m.composer.states.warned {
		return m
	}

	m.composer.states.warned = true
	reason := m.look().Console(io.Discard).Diagnose(msg.err, m.opts.Errors).Message
	warning := console.Text{Key: "screen.composer_states_unknown", Args: []any{reason}}

	return m.later(&window.Notice{Say: window.NoticeMsg{Kind: window.Warning, Text: warning}})
}

// packageState returns the state of a global package: the spinner while
// Composer looks for new versions, then what it said of it, and nothing when it
// could not tell.
func (m Model) packageState(name string) console.Cell {
	if cell, changing := m.changingState(packagePrefix + name); changing {
		return cell
	}

	states := m.composer.states
	state, told := states.found[name]

	switch {
	case !m.composer.status.Installed:
		return console.Cell{}
	case !states.answered:
		return console.Cell{Text: m.composer.spinner.View()}
	case !told:
		return console.Cell{}
	case state.Behind:
		return console.Cell{Text: m.text("screen.composer_state_out", state.Latest), Tone: console.ToneWarning}
	}

	return console.Cell{Text: m.text("screen.composer_state_current"), Tone: console.ToneGood}
}

// platformLines returns the warning that takes the place of the text of every
// row while the active PHP is older than the one that the global packages ask
// for, whose commands then do not start, and nothing otherwise.
func (m Model) platformLines() []string {
	floor, active := m.composer.floor, m.header.active
	if floor == "" || active == "" || meets(active, floor) || m.strip.Notice != nil {
		return nil
	}

	asks, has := spokenVersions(floor, active)
	warning := m.printed(func(c *console.Console) error {
		return c.Warning("screen.composer_platform", asks, has)
	})
	hint := m.printed(func(c *console.Console) error {
		return c.Next("screen.composer_platform_hint", has)
	})

	// The arrow goes right under the warning, as in the approved screen.
	return append(warning, window.WithoutBlankTop(hint)...)
}

// meets reports whether the PHP active is floor or newer. One that cannot be
// compared is taken to be.
func meets(active, floor string) bool {
	constraint, err := composer.ParseConstraint(">=" + floor)
	if err != nil {
		return true
	}

	version, err := composer.ParsePackageVersion(active)
	if err != nil {
		return true
	}

	allowed, known := constraint.AllowsPackage(version)

	return allowed || !known
}

// spokenVersions returns how the warning says both versions: their minor
// versions, and the whole ones when those are the same.
func spokenVersions(floor, active string) (asks, has string) {
	asks, has = shortMinor(floor), shortMinor(active)
	if asks == has {
		return floor, active
	}

	return asks, has
}

// shortMinor returns the minor version of version, like 8.5 for 8.5.13.
func shortMinor(version string) string {
	parts := strings.SplitN(version, ".", 3)

	return strings.Join(parts[:min(len(parts), 2)], ".")
}
