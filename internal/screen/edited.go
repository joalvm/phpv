package screen

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// againMsg is a save or an update that runs again over the php.ini files that
// someone edited by hand, which a yes to the question about them sends.
type againMsg func(m Model) (Model, tea.Cmd)

// askOverwrite asks whether to write again the php.ini of files, which someone
// edited by hand and which stopped a save or an update: nothing was written,
// and after, when there is one, tells the matrix so, which keeps what waits. A
// yes runs again, which keeps a backup of each. A question that is open keeps
// its turn.
func (m Model) askOverwrite(files []phpini.EditedFile, after func(error) tea.Msg, again againMsg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	if after != nil {
		m, cmd = m.forward(after(context.Canceled))
	}

	versions := make(console.Names, len(files))
	for i, file := range files {
		versions[i] = file.Version
	}

	asked := console.Text{
		Key:  m.opts.Translator.Plural("screen.edited_question", len(files)),
		Args: []any{versions.In(m.opts.Translator)},
	}
	yes := func() tea.Msg { return again }

	return m.tell(&notice{question: &question{text: asked, yes: yes}}), cmd
}
