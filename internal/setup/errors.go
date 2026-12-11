package setup

import (
	"errors"
	"fmt"
)

// errIncomplete reports a Service that lacks what only the program that
// runs phpv can give it: the registry key of the user environment, the
// function that announces its change, or the path of the running binary.
// It is a mistake of the program, never of the user, so no table maps it.
var errIncomplete = errors.New("setup needs the key of the user environment, the broadcast and the running binary")

// userEnvError reports a value of the user environment that phpv could not
// read or write: value is PATH or PHPV_HOME, and err what the registry
// said.
type userEnvError struct {
	value string
	err   error
}

// Error names the value and the cause.
func (e *userEnvError) Error() string {
	return fmt.Sprintf("the user %s: %v", e.value, e.err)
}

// Unwrap returns the error of the registry.
func (e *userEnvError) Unwrap() error {
	return e.err
}
