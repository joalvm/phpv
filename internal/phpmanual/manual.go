// Package phpmanual holds what the PHP manual says about the directives and
// the extensions of PHP, in the languages phpv speaks: the section of each
// directive, and one line about it and about each extension. The text is the
// manual's, word for word, and travels inside the binary.
package phpmanual

import (
	"cmp"
	"embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

//go:embed manual_en.toml manual_es.toml
var files embed.FS

// Section is a group of directives under the title the manual gives it.
type Section struct {
	Title      string   `toml:"title"`
	Directives []string `toml:"directives"`
}

// catalog is what a data file holds. Core has the sections of the core
// directives, in the order of the manual, and Sections one section for each
// extension that has directives.
type catalog struct {
	Core       []Section         `toml:"core"`
	Sections   []Section         `toml:"section"`
	Directives map[string]string `toml:"directive"`
	Extensions map[string]string `toml:"extension"`
}

// Manual is the manual in one language.
type Manual struct {
	data catalog
}

// Open returns the manual of language, a code like es. A language with no
// data reads the English manual.
func Open(language string) (*Manual, error) {
	raw, err := files.ReadFile("manual_" + language + ".toml")
	if err != nil {
		raw, err = files.ReadFile("manual_en.toml")
	}

	if err != nil {
		return nil, fmt.Errorf("read the PHP manual data: %w", err)
	}

	manual := &Manual{}
	if err := toml.Unmarshal(raw, &manual.data); err != nil {
		return nil, fmt.Errorf("decode the PHP manual data of %s: %w", language, err)
	}

	return manual, nil
}

// Directive returns the line of the directive name, or an empty text when
// the manual has none.
func (m *Manual) Directive(name string) string {
	return m.data.Directives[name]
}

// Extension returns the line of the extension name, in lowercase as phpv ext
// list names it, or an empty text when the manual has none.
func (m *Manual) Extension(name string) string {
	return m.data.Extensions[name]
}

// Sections groups directives, each one once: the core sections in the order
// of the manual, then the other sections by title, and at the end a section
// called others. A directive with no entry in the manual goes with the ones
// that share its prefix, like mail.; when none does, its prefix is the title;
// with no prefix, it goes to others. Sections with no directive are left out.
func (m *Manual) Sections(directives []string, others string) []Section {
	wanted := make(map[string]bool, len(directives))
	for _, name := range directives {
		wanted[name] = true
	}

	known := slices.Concat(m.data.Core, m.data.Sections)
	picked := make([]Section, len(known))

	for i, section := range known {
		picked[i] = Section{Title: section.Title, Directives: take(section.Directives, wanted)}
	}

	strangers := slices.Sorted(maps.Keys(wanted))
	byPrefix, loose := placeByPrefix(known, picked, strangers)

	core := len(m.data.Core)
	rest := append(picked[core:], byPrefix...)
	slices.SortStableFunc(rest, byTitle)

	all := append(picked[:core:core], rest...)
	all = append(all, Section{Title: others, Directives: loose})

	return slices.DeleteFunc(all, func(s Section) bool { return len(s.Directives) == 0 })
}

// take returns the names that are wanted, in their order, and stops wanting
// them.
func take(names []string, wanted map[string]bool) []string {
	var taken []string

	for _, name := range names {
		if wanted[name] {
			taken = append(taken, name)
			delete(wanted, name)
		}
	}

	return taken
}

// placeByPrefix adds each stranger, a directive with no entry, to the picked
// section of the first known directive with its prefix. It returns the
// sections it had to make for the prefixes no section has, and the strangers
// with no prefix.
func placeByPrefix(known, picked []Section, strangers []string) (made []Section, loose []string) {
	homes := prefixHomes(known)
	byPrefix := map[string]int{}

	for _, name := range strangers {
		prefix, _, found := strings.Cut(name, ".")
		if !found {
			loose = append(loose, name)
			continue
		}

		if home, ok := homes[prefix]; ok {
			picked[home].Directives = append(picked[home].Directives, name)
			continue
		}

		if _, ok := byPrefix[prefix]; !ok {
			byPrefix[prefix] = len(made)
			made = append(made, Section{Title: prefix})
		}

		made[byPrefix[prefix]].Directives = append(made[byPrefix[prefix]].Directives, name)
	}

	return made, loose
}

// prefixHomes returns, for each prefix, the index of the first section that
// has a directive with it.
func prefixHomes(sections []Section) map[string]int {
	homes := map[string]int{}

	for i, section := range sections {
		for _, name := range section.Directives {
			prefix, _, found := strings.Cut(name, ".")
			if _, taken := homes[prefix]; found && !taken {
				homes[prefix] = i
			}
		}
	}

	return homes
}

// byTitle orders sections by title, without regard to case or accents.
func byTitle(a, b Section) int {
	plain := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")

	return cmp.Compare(plain.Replace(strings.ToLower(a.Title)), plain.Replace(strings.ToLower(b.Title)))
}
