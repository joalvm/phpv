package phpini

import "context"

// The layers that can set a directive, as Setting names the one that does:
// the layer of the version, the global layer, or neither, which leaves the
// base: php.ini-development of the build, and PHP's own defaults.
const (
	// SettingFromVersion is a directive that the layer of the version sets.
	SettingFromVersion = "version"
	// SettingFromGlobal is a directive that the global layer sets, and the
	// layer of the version does not.
	SettingFromGlobal = globalLayerName
	// SettingFromBase is a directive that no layer sets.
	SettingFromBase = "base"
)

// Setting is what phpv ini get reads, and its --json document: the value
// that the PHP of a version uses for a directive, and the layer that sets
// it.
type Setting struct {
	// Directive is the name, like memory_limit.
	Directive string `json:"directive"`
	// Version is the minor version that PHP was asked in, like 8.5.
	Version string `json:"version"`
	// Value is what that PHP uses. For a directive that a layer sets and
	// PHP does not know, it is the value of the layer.
	Value string `json:"value"`
	// Layer is SettingFromVersion, SettingFromGlobal or SettingFromBase.
	Layer string `json:"layer"`
	// Known reports whether that PHP knows the directive.
	Known bool `json:"known"`
	// Notices name the version when its php.ini is late. phpv ini get fills
	// them in.
	Notices []Notice `json:"notices"`
	// File is the layer file that sets the directive, and "" when the base
	// php.ini of the build does. The document does not hold it.
	File string `json:"-"`
}

// GetSetting returns the value that the PHP of version uses for
// directive, which PHP gives with the php.ini of that version, or with none
// when it has none, and the layer that sets it. An empty version means the
// active one, and no active version is a *NoActiveVersionError. A version
// that is not installed is a *NotInstalledError.
//
// A directive that no layer sets and PHP does not know is an
// *UnknownDirectiveError. One that a layer sets and PHP does not know
// gives the value of the layer, with Known false. A PHP that does not run
// is a *PHPError.
func (s *Service) GetSetting(ctx context.Context, version, directive string) (Setting, error) {
	if !namePattern.MatchString(directive) {
		return Setting{}, &NameError{Name: directive}
	}

	minor, err := s.versionOrActive(version)
	if err != nil {
		return Setting{}, err
	}

	if minor == "" {
		return Setting{}, &NoActiveVersionError{}
	}

	layerPath, builds, err := s.target(minor)
	if err != nil {
		return Setting{}, err
	}

	versionLayer, err := ReadLayer(layerPath)
	if err != nil {
		return Setting{}, err
	}

	global, err := ReadLayer(s.home.GlobalLayerPath())
	if err != nil {
		return Setting{}, err
	}

	php, err := builds[0].settings(ctx)
	if err != nil {
		return Setting{}, err
	}

	setting, err := lookupSetting(directive, minor, versionLayer, global, php)
	if err != nil {
		return Setting{}, err
	}

	setting.File = s.settingFile(setting.Layer, layerPath)

	return setting, nil
}

// settingFile returns the file of the layer that sets a directive: the file
// of the version at versionPath, or the global one, and "" for the base.
func (s *Service) settingFile(layer, versionPath string) string {
	switch layer {
	case SettingFromVersion:
		return versionPath
	case SettingFromGlobal:
		return s.home.GlobalLayerPath()
	default:
		return ""
	}
}

// lookupSetting returns the Setting of directive in the version minor,
// whose layer is version, from the global layer and from php, the settings
// that its PHP knows.
func lookupSetting(directive, minor string, version, global Layer, php map[string]string) (Setting, error) {
	setting := Setting{Directive: directive, Version: minor, Layer: SettingFromBase, Notices: []Notice{}}

	layerValue, inLayer := version.Settings[directive]

	if inLayer {
		setting.Layer = SettingFromVersion
	} else if layerValue, inLayer = global.Settings[directive]; inLayer {
		setting.Layer = SettingFromGlobal
	}

	phpValue, known := php[directive]
	setting.Known = known

	switch {
	case known:
		setting.Value = phpValue
	case inLayer:
		setting.Value = layerValue
	default:
		return Setting{}, &UnknownDirectiveError{Directive: directive, Version: minor}
	}

	return setting, nil
}

// versionOrActive returns version, or the active version when version is
// empty, and "" when none is active.
func (s *Service) versionOrActive(version string) (string, error) {
	if version != "" {
		return version, nil
	}

	return s.home.Active()
}
