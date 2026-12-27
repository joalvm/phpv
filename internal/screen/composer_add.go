package screen

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/screen/list"
	"github.com/joalvm/phpv/internal/screen/config"
)

// addPause is how long the box of a new global package waits after the last key
// before it asks packagist.org.
const addPause = 300 * time.Millisecond

// composerAdd is the box that adds a global package, which asks packagist.org
// for what the user types.
type composerAdd struct {
	open bool
	list list.List

	// from is the row of the list where the cursor was when the box opened.
	from string

	// seq numbers the texts that were typed, so a wait or an answer of an older
	// one is dropped, and cancel ends the search that runs.
	seq    int
	cancel context.CancelFunc

	// pending is true while the text typed has no answer yet, and found and err
	// are the last answer, which stays until the next one.
	pending bool
	found   []composer.FoundPackage
	err     error
}

// searchDueMsg says that the pause after the text numbered seq is over.
type searchDueMsg struct{ seq int }

// foundMsg is the answer of the search of the text numbered seq.
type foundMsg struct {
	seq   int
	found []composer.FoundPackage
	err   error
}

// wait returns msg once d has passed.
func wait(d time.Duration, msg tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// adding reports whether the box of a new global package takes the keys.
func (m Model) adding() bool {
	return m.tab == Composer && m.composer.add.open
}

// openAdd opens the box, unless no PHP is active to run Composer with.
func (m Model) openAdd() (Model, tea.Cmd) {
	if m.header.read && m.header.active == "" {
		return m.tell(&notice{say: config.NoticeMsg{Err: composer.ErrNoActiveVersion}}), nil
	}

	opts := list.Options{
		Translator: m.opts.Translator, Color: m.opts.Color,
		Search: true, Delivers: true, Unmarked: true,
	}
	row, _ := m.composer.list.Current()
	m.composer.add = composerAdd{open: true, from: row.ID, seq: m.composer.add.seq + 1, list: list.New(opts)}

	return m, nil
}

// closeAdd closes the box and ends what it was asking.
func (m Model) closeAdd() Model {
	m.composer.add.stop()
	m.composer.add = composerAdd{seq: m.composer.add.seq}

	return m
}

// stop ends the search that runs, if one does, and leaves its answer behind.
func (a *composerAdd) stop() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}

	a.seq++
}

// pressInAdd applies a key to the box: esc closes it, enter adds the chosen
// package, or asks again after a failure, the arrows move among the results,
// and every other key is text. While the text has no answer yet, enter does
// nothing: the results that show are those of an older text.
func (m Model) pressInAdd(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.back):
		return m.closeAdd(), nil
	case key.Matches(msg, m.composer.keys.enter) && m.composer.add.err != nil:
		return m.askAgain()
	case key.Matches(msg, m.composer.keys.enter) && m.composer.add.pending:
		return m, nil
	case key.Matches(msg, m.composer.keys.enter):
		return m.addChosen()
	}

	before := m.composer.add.list.Query()
	m.composer.add.list, _ = m.composer.add.list.Press(msg)

	return m.retyped(before)
}

// pasteInAdd adds a paste to the text of the box.
func (m Model) pasteInAdd(msg tea.PasteMsg) (Model, tea.Cmd) {
	before := m.composer.add.list.Query()
	m.composer.add.list = m.composer.add.list.Paste(msg)

	return m.retyped(before)
}

// retyped waits for the user to stop typing once the text of the box is not
// before. The results stay meanwhile.
func (m Model) retyped(before string) (Model, tea.Cmd) {
	text := m.composer.add.list.Query()
	if text == before {
		return m, nil
	}

	add := &m.composer.add
	add.stop()
	add.err = nil
	add.pending = strings.TrimSpace(text) != ""

	if !add.pending {
		add.found = nil

		return m, nil
	}

	return m, tea.Batch(m.opts.Pause(addPause, searchDueMsg{seq: add.seq}), m.spinWhileNoResults())
}

// spinWhileNoResults turns the spinner of the box while it has no results to
// show.
func (m Model) spinWhileNoResults() tea.Cmd {
	if len(m.composer.add.found) > 0 {
		return nil
	}

	return m.composer.spinner.Tick
}

// askAgain asks once more after a failure, at once.
func (m Model) askAgain() (Model, tea.Cmd) {
	add := &m.composer.add
	add.stop()
	add.err, add.pending = nil, true
	m, cmd := m.searchPackages()

	return m, tea.Batch(cmd, m.spinWhileNoResults())
}

// searched takes the end of a pause or the answer of a search.
func (m Model) searched(msg tea.Msg) (Model, tea.Cmd) {
	add := &m.composer.add

	switch msg := msg.(type) {
	case searchDueMsg:
		if add.open && msg.seq == add.seq {
			return m.searchPackages()
		}
	case foundMsg:
		if add.open && msg.seq == add.seq {
			add.stop()
			add.pending, add.found, add.err = false, msg.found, msg.err
		}
	}

	return m, nil
}

// searchPackages asks packagist.org for the text of the box.
func (m Model) searchPackages() (Model, tea.Cmd) {
	ctx, cancel := context.WithCancel(m.ctx)
	m.composer.add.cancel = cancel

	seq, text := m.composer.add.seq, m.composer.add.list.Query()

	return m, func() tea.Msg {
		found, err := m.opts.Composer.SearchPackages(ctx, text)

		return foundMsg{seq: seq, found: found, err: err}
	}
}

// addTitle returns the title of the box.
func (m Model) addTitle() string {
	return m.text("screen.composer_add_title")
}

// addHints returns the keys that the bottom line of the box names.
func (m Model) addHints() string {
	hints := []config.Hint{
		{Key: "enter", Word: m.text("screen.word_add")},
		{Key: "esc", Word: m.text("screen.word_close")},
	}
	pieces := make([]string, len(hints))

	for i, hint := range hints {
		pieces[i] = hint.Key + " " + hint.Word
	}

	return strings.Join(pieces, strings.Repeat(" ", minGap))
}

// failureLines returns why a search failed, with its hint, at width.
func (m Model) failureLines(err error, width int) []string {
	said := config.NoticeMsg{Err: err}

	return m.fitted(withoutBlankTop(m.messageLines(said, m.frameWidth())), width)
}
