package screen

import "github.com/joalvm/phpv/internal/console"

// beside is what the state column keeps beside the bar of a change: the
// percentage, which is at most 100 %, and one column more.
const beside = 7

// changeBar returns what a row shows while a change runs on it: the bar of width
// cells and its percentage when the change has one row and its download has a
// size, the percentage alone when there is no room for a cell, and the spinner
// when there is nothing to measure.
func (m Model) changeBar(width int) string {
	progress := m.work.progress
	if len(m.work.rows) != 1 || progress.Done || progress.Total <= 0 {
		return m.work.spinner.View()
	}

	cells, percent := console.Bar(width, progress.Received, progress.Total)
	percentage := m.text("console.percentage", percent)

	if width == 0 {
		return percentage
	}

	return m.paint(cells[0].Tone, cells[0].Text) + m.paint(cells[1].Tone, cells[1].Text) + " " + percentage
}
