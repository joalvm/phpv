package window

import "github.com/joalvm/phpv/internal/console"

// Bar returns what a row shows while the change of w runs on it alone: the bar
// of width cells and its percentage when its download has a size, the
// percentage alone when there is no room for a cell, and the spinner when there
// is nothing to measure.
func (l Look) Bar(w Work, width int) string {
	progress := w.Progress
	if progress.Done || progress.Total <= 0 {
		return w.Spinner.View()
	}

	cells, percent := console.Bar(width, progress.Received, progress.Total)
	percentage := l.Text("console.percentage", percent)

	if width == 0 {
		return percentage
	}

	return l.Paint(cells[0].Tone, cells[0].Text) + l.Paint(cells[1].Tone, cells[1].Text) + " " + percentage
}
