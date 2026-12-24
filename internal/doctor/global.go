package doctor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// globalCommand returns the name of the first command of the global packages
// of Composer in alphabetical order, without its .bat, or "" when there is
// none. A folder that cannot be read has no command that phpv can name.
func (s *Service) globalCommand() string {
	entries, err := os.ReadDir(s.home.ComposerBinDir())
	if err != nil {
		return ""
	}

	var names []string

	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if !entry.IsDir() && strings.EqualFold(ext, ".bat") {
			names = append(names, strings.TrimSuffix(entry.Name(), ext))
		}
	}

	if len(names) == 0 {
		return ""
	}

	return slices.MinFunc(names, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
}

// withGlobalCommands returns found, what composerInPath found of Composer
// itself, unless that is fine and the PATH of the terminal does not hold the
// folder of the global commands, when there are any: that is its problem then.
func (s *Service) withGlobalCommands(found Result) Result {
	command := s.globalCommand()
	if found.Status != StatusOK || command == "" {
		return found
	}

	folder := s.home.ComposerBinDir()
	entries := filepath.SplitList(s.opts.Getenv("PATH"))

	if slices.ContainsFunc(entries, func(entry string) bool { return sameProgram(entry, folder) }) {
		return found
	}

	return globalNotFound(folder, command, s.reopenHint("composer_in_path_global", folder))
}

// globalNotFound is the problem of a terminal that does not find the global
// commands, which folder holds and command is one of.
func globalNotFound(folder, command string, hint Text) Result {
	return problem("composer_in_path", say("composer_in_path_global", command, folder), hint, []string{folder})
}
