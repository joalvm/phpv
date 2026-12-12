package setup

import (
	"errors"
	"fmt"

	"github.com/joalvm/phpv/internal/phpini"
)

// errIncomplete reports a Service that lacks what only the program that
// runs phpv can give it: the registry key of the user environment, the
// function that announces its change, the path of the running binary, the
// Composer service or the environment of the process. It is a mistake of
// the program, never of the user, so no table maps it.
var errIncomplete = errors.New("setup needs the key of the user environment, the broadcast, the running binary, the Composer service and the process environment")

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

// editedError reports a migration that a php.ini edited by hand stops. It
// holds the *phpini.EditedError as a field and never unwraps to it: the
// table of phpini maps that error to a hint that offers --force, a flag that
// phpv setup lacks, so phpv setup maps this one itself.
type editedError struct {
	edited *phpini.EditedError
}

// Error is the message of the error of phpini.
func (e *editedError) Error() string {
	return e.edited.Error()
}

// versions returns the minor versions whose php.ini was edited, in order.
func (e *editedError) versions() []string {
	versions := make([]string, 0, len(e.edited.Files))
	for _, file := range e.edited.Files {
		versions = append(versions, file.Version)
	}

	return versions
}
