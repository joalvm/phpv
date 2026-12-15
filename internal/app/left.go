package app

import "github.com/joalvm/phpv/internal/console"

// traceLeft returns what home calls for each entry that a clean-up leaves:
// a line on stderr, shown with --verbose only, that names the entry and says
// why it stayed.
func traceLeft(out *console.Console) func(path string, reason error) {
	return func(path string, reason error) {
		out.Trace("kept %s for a later run: %v", path, reason)
	}
}
