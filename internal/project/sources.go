package project

import (
	"slices"

	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// addSources puts in each of missing, the extensions that a sync found that
// some target versions lack, where it comes from, and whether an installed
// version that does not lack it has it. global says that the targets are every
// installed version.
func (s *Service) addSources(missing []phpini.NeedsPECL, global bool) {
	if len(missing) == 0 {
		return
	}

	matrix, err := s.ini.ExtensionMatrix("")

	for i, extension := range missing {
		source := phpbuild.SourceOf(extension.Name)
		missing[i].Source, missing[i].URL = string(source), source.URL(extension.Name)
		// Without the matrix, the warning names the versions that lack it,
		// which is true in any case.
		missing[i].Elsewhere = err != nil || elsewhere(matrix, extension, global)
	}
}

// elsewhere reports whether a version of matrix that does not lack missing has
// it: a target, which builds it in or has its DLL, or, without global, another
// version that has its DLL.
func elsewhere(matrix phpini.ExtensionMatrix, missing phpini.NeedsPECL, global bool) bool {
	return slices.ContainsFunc(matrix.Versions, func(version string) bool {
		return !slices.Contains(missing.Versions, version) && (global || hasDLL(matrix, missing.Name, version))
	})
}

// hasDLL reports whether the build of version has a DLL of the extension name.
func hasDLL(matrix phpini.ExtensionMatrix, name, version string) bool {
	return slices.ContainsFunc(matrix.Extensions, func(row phpini.ExtensionRow) bool {
		return row.Name == name && row.Effective[version] != phpini.EffectiveMissing
	})
}
