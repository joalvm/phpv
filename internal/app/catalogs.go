package app

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// catalogs returns the catalog pair of every package of phpv with texts.
// A package that brings texts adds its pair here, and the catalogs test
// checks it.
func catalogs() []i18n.Pair {
	return []i18n.Pair{
		{EN: messagesEN(), ES: messagesES()},
		{EN: console.MessagesEN(), ES: console.MessagesES()},
	}
}
