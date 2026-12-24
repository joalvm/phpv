package app

import (
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
)

// textOnly is the annotation of a command that has no data to give: all it
// does is print text, or open the screen.
const textOnly = "phpv.text-only"

// execute runs root, which already holds args. With --json it refuses, as a
// bad usage, what would print text where a script expects a document: the
// help, which a command with nothing else to do prints too, and every textOnly
// command.
func execute(root *cobra.Command, args []string) error {
	if !readGlobalFlags(args).json {
		return root.Execute()
	}

	var refused error

	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		asked := cmd.CommandPath()
		if help, err := cmd.Flags().GetBool("help"); err == nil && help {
			asked += " --help"
		}

		refused = noJSON(asked)
	})
	// cobra adds its help command to the tree only as it runs.
	root.InitDefaultHelpCmd()
	refuseTextOnly(root)

	if err := root.Execute(); err != nil {
		return err
	}

	return refused
}

// refuseTextOnly makes every textOnly command below cmd return its refusal
// instead of running. cobra still checks its arguments first.
func refuseTextOnly(cmd *cobra.Command) {
	for _, sub := range cmd.Commands() {
		if _, ok := sub.Annotations[textOnly]; ok {
			sub.RunE = func(run *cobra.Command, _ []string) error { return noJSON(run.CommandPath()) }
		}

		refuseTextOnly(sub)
	}
}

// noJSON is the error of --json where asked, the command as the user typed
// it, has no data to give.
func noJSON(asked string) error {
	return &console.UserError{
		Code:        console.CodeUsage,
		MessageKey:  "app.no_json",
		MessageArgs: []any{asked},
		HintKey:     "app.no_json_hint",
		BadUsage:    true,
	}
}
