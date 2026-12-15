package app

import "github.com/joalvm/phpv/internal/console"

// traceLeft returns what home.Home.Clean calls for each temporary entry it
// leaves: a line on stderr, shown with --verbose only, that names the entry
// and says why it stayed.
func traceLeft(out *console.Console) func(path string, reason error) {
	return func(path string, reason error) {
		out.Trace("kept the temporary entry %s: %v", path, reason)
	}
}
