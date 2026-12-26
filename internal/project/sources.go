package project

import (
	"slices"

	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// addSources puts in each of missing, the extensions that a sync found that
// its PHP lacks, where it comes from, and whether another installed version
// has it.
func (s *Service) addSources(missing []phpini.NeedsPECL) {
	if len(missing) == 0 {
		return
	}

	matrix, err := s.ini.ExtensionMatrix("")

	for i, extension := range missing {
		source := phpbuild.SourceOf(extension.Name)
		missing[i].Source, missing[i].URL = string(source), source.URL(extension.Name)
		// Without the matrix, the warning names the versions that lack it,
		// which is true in any case.
		missing[i].Elsewhere = err != nil || elsewhere(matrix, extension)
	}
}

// elsewhere reports whether a version of matrix that does not lack missing has
// its DLL.
func elsewhere(matrix phpini.ExtensionMatrix, missing phpini.NeedsPECL) bool {
	return slices.ContainsFunc(matrix.Versions, func(version string) bool {
		return !slices.Contains(missing.Versions, version) && hasDLL(matrix, missing.Name, version)
	})
}

// hasDLL reports whether the build of version has a DLL of the extension name.
func hasDLL(matrix phpini.ExtensionMatrix, name, version string) bool {
	return slices.ContainsFunc(matrix.Extensions, func(row phpini.ExtensionRow) bool {
		return row.Name == name && row.Effective[version] != phpini.EffectiveMissing
	})
}
