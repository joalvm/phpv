package platform

import "golang.org/x/sys/windows"

// UserUILanguage returns the first preferred UI language of the user, like
// es-ES, or an empty string when Windows gives none. The language is a
// preference with a fallback, so a failed read chooses the next rule
// instead of stopping the command.
func UserUILanguage() string {
	languages, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(languages) == 0 {
		return ""
	}

	return languages[0]
}
