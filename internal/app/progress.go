package app

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
)

// progressReporter returns what the download clients of a run call with
// each count of a file. A count hands the bytes received and the size of the
// file to the console, which draws the line of progress, and the end of a
// file erases it, so a file that follows starts a line of its own.
func progressReporter(out *console.Console) func(download.Progress) {
	return func(p download.Progress) {
		if p.Done {
			out.ClearProgress()

			return
		}

		out.Progress(p.Received, p.Total)
	}
}
