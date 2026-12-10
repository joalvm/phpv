// Package app is the top of phpv. For each run it builds the translator
// in the chosen language, the console and the root command, runs the
// command, and turns its result into an exit code. Only cmd/phpv calls
// it, and no package imports it.
package app

import (
	"fmt"
	"io"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// Deps is what a run of phpv takes from the process. cmd/phpv fills it
// from the real process; a test fills it with buffers and a fake
// environment, so tests run in parallel.
type Deps struct {
	// Args are the arguments after the program name.
	Args   []string
	Stdout io.Writer
	Stderr io.Writer

	// Getenv reads one environment variable, like os.Getenv.
	Getenv func(string) string

	// UILanguage is the user's UI language, like es-ES, or empty.
	UILanguage string
}

// Run runs phpv once with deps and returns its exit code.
func Run(deps Deps) int {
	// cobra reads os.Args when it gets nil, so no arguments are an empty
	// slice.
	args := deps.Args
	if args == nil {
		args = []string{}
	}

	translator := newTranslator(deps)
	flags := readGlobalFlags(args)
	out := console.New(console.Options{
		Stdout:     deps.Stdout,
		Stderr:     deps.Stderr,
		Translator: translator,
		JSON:       flags.json,
		Verbose:    flags.verbose,
	})

	root := newRoot(translator, out)
	root.SetArgs(args)
	root.SetOut(deps.Stdout)
	root.SetErr(deps.Stderr)

	return out.Report(root.Execute(), nil)
}

// newTranslator builds the translator of the chosen language from the
// translation files embedded in phpv. Choose returns only a language of
// the list, so its only failure is a broken translation file: a mistake
// in phpv's own files that no input can cause, and that the test of the
// translation files catches first.
func newTranslator(deps Deps) *i18n.Translator {
	lang := i18n.Choose(deps.Getenv, deps.UILanguage)

	translator, err := i18n.New(lang)
	if err != nil {
		panic(fmt.Sprintf("app: build the translator: %v", err))
	}

	return translator
}
