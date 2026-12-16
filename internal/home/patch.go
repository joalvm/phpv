package home

import (
	"github.com/joalvm/phpv/internal/phpbuild"
)

// Patch returns the patch of the installed minor version: the product
// version of its php.exe, like 8.5.13 for 8.5. It returns false when phpv
// cannot read one: the name is no minor version, there is no php.exe, or its
// product version is no patch release. The version stays installed then, so
// a command may show its minor version in place of its patch.
func (h Home) Patch(minor string) (phpbuild.Version, bool) {
	dir, err := h.VersionPath(minor)
	if err != nil {
		return phpbuild.Version{}, false
	}

	return h.patchOf(dir)
}
