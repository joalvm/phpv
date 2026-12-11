package platformtest

import (
	"fmt"
	"os"
)

// coverDirVariable is the variable that a program built with -cover reads
// to find the folder where it writes its coverage.
const coverDirVariable = "GOCOVERDIR"

// OwnCoverage makes the test binary, started again as a program, write its
// coverage to dir, a folder of its own, and not to the GOCOVERDIR that it
// inherited. Under -cover, every copy of the test binary writes its
// coverage to that folder when it exits, and on Windows copies that share
// it can fail to rename their files there and print the error into the
// output that the test reads.
//
// A program that a command line starts, like the EDITOR of a test, has no
// room in that line for an environment, so it calls OwnCoverage itself,
// before it exits: a test binary writes its coverage from a hook that runs
// as it exits, which reads the variable then. When no GOCOVERDIR was
// inherited, nothing is written and OwnCoverage does nothing.
//
// A program that outlives its test, because the test let it go, has no
// folder of the test to write to: the folder would be removed while the
// program still writes into it. An empty dir makes such a program write
// no coverage.
func OwnCoverage(dir string) error {
	if os.Getenv(coverDirVariable) == "" {
		return nil
	}

	if dir == "" {
		return os.Unsetenv(coverDirVariable)
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create the coverage folder %s: %w", dir, err)
	}

	if err := os.Setenv(coverDirVariable, dir); err != nil {
		return fmt.Errorf("set %s to %s: %w", coverDirVariable, dir, err)
	}

	return nil
}
