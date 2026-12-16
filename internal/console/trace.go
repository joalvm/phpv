package console

import "fmt"

// Trace writes a faint line of detail on stderr, in English and not
// translated, when --verbose is on, and nothing otherwise. It is for what a
// command does and keeps going, like a launcher it could not refresh, so
// the one who asks for detail finds it.
func (c *Console) Trace(format string, args ...any) {
	if !c.opts.Verbose {
		return
	}

	_ = c.detail(&c.stderr, literal(fmt.Sprintf(format, args...), ToneFaint))
}
