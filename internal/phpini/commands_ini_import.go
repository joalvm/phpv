package phpini

import "strings"

// printImport prints what phpv ini import did: for each version, each
// entry that moved into its layer, each entry that stayed out with its
// reason, and where the old php.ini was saved. With --json it prints the
// document alone.
func (c commands) printImport(result ImportResult) error {
	var lines []string

	for _, version := range result.Versions {
		for _, imported := range version.Imported {
			lines = append(lines, c.texts.Text("phpini.imported", version.Version, layerEntry(imported)))
		}

		for _, out := range version.LeftOut {
			lines = append(lines, c.texts.Text("phpini.left_out_"+string(out.Reason), version.Version, out.Name))
		}

		if version.Backup != nil {
			lines = append(lines, c.texts.Text("phpini.import_backup", version.Version, *version.Backup))
		}
	}

	if len(lines) == 0 {
		lines = append(lines, c.texts.Text("phpini.import_none"))
	}

	return c.out.Print(strings.Join(lines, "\n"), result)
}

// layerEntry says an imported entry as a layer file holds it: gd = true
// for an extension that is on, memory_limit = "512M" for a setting.
func layerEntry(entry ChangedName) string {
	if entry.Kind == KindExtension {
		return entry.Name + " = " + map[string]string{string(ExtensionOn): "true", string(ExtensionOff): "false"}[*entry.Value]
	}

	return entry.Name + ` = "` + *entry.Value + `"`
}
