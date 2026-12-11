package phpini

// Paths are the files that phpv ini path prints, and its --json document.
// The fields of a version are nil, and print as null, when no version is
// asked for and none is active.
type Paths struct {
	// GlobalLayer is config\global.toml.
	GlobalLayer string `json:"global_layer"`
	// Version is the minor version of the other paths, like 8.5.
	Version *string `json:"version"`
	// VersionLayer is the layer of that version, like config\8.5.toml.
	VersionLayer *string `json:"version_layer"`
	// PHPIni is the php.ini of that version.
	PHPIni *string `json:"php_ini"`
}

// Paths returns the path of the global layer and, for version or, when it
// is empty, for the active version, the paths of its layer and of its
// php.ini, which may not exist yet. With neither, it returns the global
// layer alone. A version that is not installed is a *NotInstalledError.
func (s *Service) Paths(version string) (Paths, error) {
	paths := Paths{GlobalLayer: s.home.GlobalLayerPath()}

	minor, err := s.versionOrActive(version)
	if err != nil {
		return Paths{}, err
	}

	if minor == "" {
		return paths, nil
	}

	layer, builds, err := s.target(minor)
	if err != nil {
		return Paths{}, err
	}

	ini := builds[0].iniPath()
	paths.Version, paths.VersionLayer, paths.PHPIni = &minor, &layer, &ini

	return paths, nil
}
