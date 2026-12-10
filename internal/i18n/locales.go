package i18n

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// embedded holds the translation files of every language, as
// locales/<language>/<package>.toml.
//
//go:embed locales
var embedded embed.FS

// locales returns the translation files embedded in phpv, with the folder
// of each language at the root.
func locales() (fs.FS, error) {
	fsys, err := fs.Sub(embedded, "locales")
	if err != nil {
		return nil, fmt.Errorf("open the embedded translation files: %w", err)
	}

	return fsys, nil
}

// translationFiles returns the translation files in the folder of lang,
// like es/app.toml. Only a <package>.toml file is a translation file:
// anything else in the folder is never read.
func translationFiles(fsys fs.FS, lang Lang) ([]string, error) {
	entries, err := fs.ReadDir(fsys, string(lang))
	if err != nil {
		return nil, fmt.Errorf("read the folder of %s: %w", lang, err)
	}

	var files []string

	for _, entry := range entries {
		if entry.Type().IsRegular() && path.Ext(entry.Name()) == ".toml" {
			files = append(files, path.Join(string(lang), entry.Name()))
		}
	}

	return files, nil
}

// textKey returns the key that code reads a text by, from the file that
// holds the text and its name there: root_short in es/app.toml is
// app.root_short.
func textKey(file, name string) string {
	return strings.TrimSuffix(path.Base(file), ".toml") + "." + name
}
