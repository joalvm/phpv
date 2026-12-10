package console

import "github.com/joalvm/phpv/internal/i18n"

// MessagesEN returns the English catalog of console.
func MessagesEN() i18n.Catalog {
	return i18n.Catalog{
		"console.unexpected":      "something went wrong that phpv did not expect",
		"console.unexpected_hint": "Run the command again with --verbose, and report what it prints as an issue of phpv on GitHub",
	}
}
