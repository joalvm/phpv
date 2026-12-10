package app

import "github.com/joalvm/phpv/internal/i18n"

func messagesES() i18n.Catalog {
	return i18n.Catalog{
		"app.root_short": "Instala PHP en Windows, cambia de versión y genera cada php.ini",
		"app.root_long": "phpv instala las builds oficiales de PHP para Windows y cambia la versión activa " +
			"a través de una carpeta del PATH. Genera el php.ini de cada versión a partir de capas, una " +
			"global y una por versión, así que un ajuste escrito una vez llega a todas las versiones. " +
			"Composer siempre se ejecuta con el PHP activo.",

		"app.flag_help":    "Muestra la ayuda de un comando",
		"app.flag_version": "Muestra la versión de phpv",

		"app.flag_json":    "Imprime el resultado, o el error, como JSON en stdout",
		"app.flag_verbose": "Muestra la cadena completa de un error",

		"app.unknown_command":    "comando desconocido %q",
		"app.unknown_flag":       "opción desconocida %q",
		"app.flag_needs_value":   "la opción %q necesita un valor",
		"app.invalid_flag_value": "%q no es un valor válido para %q",
		"app.unknown_shell":      "shell desconocida %q",
		"app.wrong_arguments":    "el número de argumentos de %q debe ser %d",
		"app.usage_hint":         "Ejecuta %s --help",

		"app.help_short": "Muestra la ayuda de cualquier comando",
		"app.help_long":  "phpv help <comando> muestra la ayuda de ese comando, igual que phpv <comando> --help.",

		"app.completion_short": "Imprime el script de autocompletado de una shell",
		"app.completion_long": "Imprime el script que autocompleta los comandos y las opciones de phpv " +
			"en PowerShell, bash, zsh o fish.\n\n" +
			"PowerShell, en tu perfil:\n  phpv completion powershell | Out-String | Invoke-Expression\n\n" +
			"bash, en ~/.bashrc:\n  source <(phpv completion bash)\n\n" +
			"zsh, en ~/.zshrc, después de compinit:\n  source <(phpv completion zsh)\n\n" +
			"fish, en ~/.config/fish/config.fish:\n  phpv completion fish | source",

		"app.usage_title":        "Uso",
		"app.commands_title":     "Comandos",
		"app.flags_title":        "Opciones",
		"app.global_flags_title": "Opciones globales",
		"app.more_help":          "Ejecuta %s [command] --help para saber más de un comando",
	}
}
