package doctor

import (
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// sibling returns the text whose key is the one of text with ending after it,
// and no arguments: the title and the datum of a result are kept in the
// translation files beside its message.
func sibling(text Text, ending string) Text {
	return Text{Key: text.Key + ending}
}

// value returns the text of a value of the machine, like a path or a number,
// as the datum of a result.
func value(v string) Text {
	text := console.Value(v)

	return Text{Key: text.Key, Args: text.Args}
}

// fromFolderName returns the datum for path, which a check found: from the
// name of the phpv folder on, like phpv\bin\composer.exe. A path outside the
// folder stays as it is.
func (s *Service) fromFolderName(path string) Text {
	root := s.home.Root()

	rel, inside := within(root, path)
	if !inside {
		return value(path)
	}

	return value(filepath.Join(filepath.Base(root), rel))
}

// insideFolder returns the datum for path, which a check found: from inside
// the phpv folder, like versions\8.5\php.ini. A path outside the folder stays
// as it is.
func (s *Service) insideFolder(path string) Text {
	rel, inside := within(s.home.Root(), path)
	if !inside {
		return value(path)
	}

	return value(rel)
}

// within returns path relative to folder, and whether path is inside it.
func within(folder, path string) (string, bool) {
	rel, err := filepath.Rel(folder, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}

	return rel, true
}
