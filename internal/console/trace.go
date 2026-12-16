package console

import "fmt"

// Trace writes a line of detail on stderr, in English and not translated,
// when --verbose is on, and nothing otherwise. It is for what a command
// does and keeps going, like a launcher it could not refresh, so the one
// who asks for detail finds it. The line starts with "phpv: ", as the line
// of an error chain does.
func (c *Console) Trace(format string, args ...any) {
	if !c.opts.Verbose {
		return
	}

	c.ClearProgress()

	_, _ = fmt.Fprintf(c.opts.Stderr, "phpv: "+format+"\n", args...)
}
