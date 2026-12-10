package app

import "github.com/joalvm/phpv/internal/i18n"

func messagesEN() i18n.Catalog {
	return i18n.Catalog{
		"app.root_short": "Install PHP on Windows, switch versions and generate each php.ini",
		"app.root_long": "phpv installs the official PHP builds for Windows and switches the active version " +
			"through one folder in the PATH. It generates each version's php.ini from layers, a global one " +
			"and one per version, so a setting written once reaches every version. Composer always runs " +
			"with the active PHP.",

		"app.flag_help":    "Show the help of a command",
		"app.flag_version": "Show the version of phpv",

		"app.flag_json":    "Print the result, or the error, as JSON on stdout",
		"app.flag_verbose": "Show the full chain of an error",

		"app.unknown_command":    "unknown command %q",
		"app.unknown_flag":       "unknown flag %q",
		"app.flag_needs_value":   "the flag %q needs a value",
		"app.invalid_flag_value": "%q is not a valid value for %q",
		"app.unknown_shell":      "unknown shell %q",
		"app.wrong_arguments":    "the number of arguments of %q must be %d",
		"app.usage_hint":         "Run %s --help",

		"app.help_short": "Show the help of any command",
		"app.help_long":  "phpv help <command> shows the help of that command, the same as phpv <command> --help.",

		"app.completion_short": "Print the completion script of a shell",
		"app.completion_long": "Print the script that completes the commands and flags of phpv " +
			"in PowerShell, bash, zsh or fish.\n\n" +
			"PowerShell, in your profile:\n  phpv completion powershell | Out-String | Invoke-Expression\n\n" +
			"bash, in ~/.bashrc:\n  source <(phpv completion bash)\n\n" +
			"zsh, in ~/.zshrc, after compinit:\n  source <(phpv completion zsh)\n\n" +
			"fish, in ~/.config/fish/config.fish:\n  phpv completion fish | source",

		"app.usage_title":        "Usage",
		"app.commands_title":     "Commands",
		"app.flags_title":        "Flags",
		"app.global_flags_title": "Global flags",
		"app.more_help":          "Run %s [command] --help for more about a command",
	}
}
