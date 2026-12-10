package console

import "github.com/joalvm/phpv/internal/i18n"

// MessagesES returns the Spanish catalog of console.
func MessagesES() i18n.Catalog {
	return i18n.Catalog{
		"console.unexpected":      "algo salió mal y phpv no lo esperaba",
		"console.unexpected_hint": "Vuelve a ejecutar el comando con --verbose y reporta lo que muestre como un issue de phpv en GitHub",
	}
}
