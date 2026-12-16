package app

import (
	"strconv"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
)

// megabyte is the unit of the line of progress: 1,048,576 bytes.
const megabyte = 1 << 20

// progressReporter returns what the download clients of a run call with
// each count of a file. A count shows the line of progress on the console,
// and the end of a file erases it, so a file that follows starts a line of
// its own.
func progressReporter(translator *i18n.Translator, out *console.Console) func(download.Progress) {
	return func(p download.Progress) {
		if p.Done {
			out.ClearProgress()

			return
		}

		out.Progress(progressText(translator, p))
	}
}

// progressText returns the line of progress of a count: the megabytes
// received and, when the server gave the size of the file, that size and
// the percentage. The line carries no address, since the line that says
// which file phpv downloads names it.
func progressText(translator *i18n.Translator, p download.Progress) string {
	received := megabytes(p.Received)

	if p.Total <= 0 {
		return translator.Text("app.download_progress_unsized", received)
	}

	// The percentage rounds down, so 100 shows only when every byte arrived.
	percent := min(100, p.Received*100/p.Total)

	return translator.Text("app.download_progress", received, megabytes(p.Total), percent)
}

// megabytes writes a count of bytes as megabytes with one decimal and a
// point, in every language.
func megabytes(n int64) string {
	return strconv.FormatFloat(float64(n)/megabyte, 'f', 1, 64)
}
