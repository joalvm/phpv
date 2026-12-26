package project

import (
	"errors"

	"github.com/joalvm/phpv/internal/console"
)

// errCheckWrites is the detail of the bad usage of --check with a flag of a run
// that writes.
var errCheckWrites = errors.New("project: --check writes nothing, so it takes no --dry-run and no --force")

// codeNoPHP is the code of a project that no version of PHP meets, when no PHP
// is active to go on with.
const codeNoPHP = "no_php_for_project"

// NoPHPError is a project that no version of PHP meets, in a run where no PHP
// is active to go on with.
type NoPHPError struct {
	// Requires is the constraint of PHP of the project, or empty when it says
	// nothing and its packages refuse every version.
	Requires string
}

// Error says that no version of PHP meets the project.
func (e *NoPHPError) Error() string {
	if e.Requires == "" {
		return "no version of PHP meets the project"
	}

	return "no version of PHP meets " + e.Requires
}

// ErrorTable maps the errors of phpv sync to the code, the message and the
// hint that the user reads. The errors of the versions and of the project
// files are the ones that versions.ErrorTable, phpini.ErrorTable and
// composer.ErrorTable map.
func ErrorTable() console.Table {
	return console.Table{
		console.Typed(func(e *NoPHPError) console.UserError {
			if e.Requires == "" {
				return console.UserError{
					Code: codeNoPHP, MessageKey: "project.no_php_for_project_packages", HintKey: "project.no_php_for_project_packages_hint",
				}
			}

			return console.UserError{
				Code: codeNoPHP, MessageKey: "project.no_php_for_project", MessageArgs: []any{e.Requires},
				HintKey: "project.no_php_for_project_hint", HintArgs: []any{e.Requires},
			}
		}),
	}
}
