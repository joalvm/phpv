package phpexec

import (
	"cmp"
	"time"
)

// DefaultWait is how long a run of PHP that phpv starts for itself may take
// before phpv stops it. PHP starts in a fraction of a second: a run that
// lasts this long is held, as by a debugger that waits for an IDE, and must
// not keep the lock of the phpv folder.
const DefaultWait = 30 * time.Second

// WithWait returns a PHP like p whose runs, but the one of Attach, are
// stopped after wait. Zero means DefaultWait. A test sets it in
// milliseconds, so no test waits seconds for a PHP that never ends.
func (p PHP) WithWait(wait time.Duration) PHP {
	p.wait = wait

	return p
}

// bound returns how long a run of p may take: its wait, or DefaultWait when
// it has none.
func (p PHP) bound() time.Duration {
	return cmp.Or(p.wait, DefaultWait)
}
