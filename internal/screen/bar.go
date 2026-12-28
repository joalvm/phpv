package screen

// beside is what the state column keeps beside the bar of a change: the
// percentage, which is at most 100 %, and one column more.
const beside = 7

// changeBar returns what a row shows while a change runs on it: the bar of
// width cells when the change has one row, and the spinner when it has more.
func (m Model) changeBar(width int) string {
	if len(m.work.rows) != 1 {
		return m.work.Spinner.View()
	}

	return m.look().Bar(m.work.Work, width)
}
