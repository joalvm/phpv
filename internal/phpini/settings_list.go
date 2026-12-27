package phpini

import (
	"context"
	"maps"
	"slices"
)

// SettingList is the settings as the PHP of each version uses them, which
// phpv ini list prints and its --json document is.
type SettingList struct {
	// Versions are the columns: the installed versions sorted as numbers, or
	// the one version that was asked for.
	Versions []string `json:"versions"`
	// Settings are the rows, sorted by directive.
	Settings []SettingValues `json:"settings"`
	// Notices name the versions whose php.ini is late. phpv ini list fills
	// them in.
	Notices []Notice `json:"notices"`
}

// SettingValues is one directive in every version of a SettingList.
type SettingValues struct {
	// Directive is the name, like memory_limit.
	Directive string `json:"directive"`
	// Values is what the PHP of each column version uses, or nil when it does
	// not know the directive.
	Values map[string]*string `json:"values"`
	// SetBy is SettingFromVersion, SettingFromGlobal or SettingFromBase, by
	// column version.
	SetBy map[string]string `json:"set_by"`
	// Global is the value that the user set for every version, as they wrote
	// it, or nil when they set none.
	Global *string `json:"global"`
	// Layers is the value that the user set for each column version alone, as
	// they wrote it, or nil when they set none. It is what a screen compares a
	// change with, for PHP gives back another text, like 1 for On. The document
	// does not hold it.
	Layers map[string]*string `json:"-"`
}

// settingColumn is one version of the settings: its layer and the settings
// that its PHP knows.
type settingColumn struct {
	minor string
	layer Layer
	php   map[string]string
}

// SettingList returns the settings of the installed versions, or of version
// alone when it is not empty, which must be installed: each directive that
// the PHP of a column knows, or that the settings of a column set. It runs
// the PHP of each column version once, with its php.ini, or with none when it
// has none; a PHP that does not run is a *PHPError. With no version installed
// it has no column and no row.
func (s *Service) SettingList(ctx context.Context, version string) (SettingList, error) {
	list := SettingList{Versions: []string{}, Settings: []SettingValues{}, Notices: []Notice{}}

	_, builds, err := s.target(version)
	if err != nil || len(builds) == 0 {
		return list, err
	}

	global, err := ReadLayer(s.home.GlobalLayerPath())
	if err != nil {
		return list, err
	}

	columns := make([]settingColumn, 0, len(builds))

	for _, b := range builds {
		col, err := s.readSettingColumn(ctx, b)
		if err != nil {
			return list, err
		}

		columns = append(columns, col)
		list.Versions = append(list.Versions, b.minor)
	}

	for _, name := range settingNames(global, columns) {
		list.Settings = append(list.Settings, settingValues(name, global, columns))
	}

	return list, nil
}

// readSettingColumn reads the layer of the version b and asks its PHP.
func (s *Service) readSettingColumn(ctx context.Context, b build) (settingColumn, error) {
	path, err := s.home.LayerPath(b.minor)
	if err != nil {
		return settingColumn{}, err
	}

	layer, err := ReadLayer(path)
	if err != nil {
		return settingColumn{}, err
	}

	php, err := b.settings(ctx)

	return settingColumn{minor: b.minor, layer: layer, php: php}, err
}

// settingNames returns, sorted, the directives that a layer sets and those
// that the PHP of a column knows.
func settingNames(global Layer, columns []settingColumn) []string {
	names := map[string]bool{}

	for name := range global.Settings {
		names[name] = true
	}

	for _, col := range columns {
		for name := range col.layer.Settings {
			names[name] = true
		}

		for name := range col.php {
			names[name] = true
		}
	}

	return slices.Sorted(maps.Keys(names))
}

// valueOf returns the value that values holds for name, or nil when it
// holds none.
func valueOf(values map[string]string, name string) *string {
	value, found := values[name]
	if !found {
		return nil
	}

	return &value
}

// settingValues returns the row of directive in columns, over the global
// layer.
func settingValues(directive string, global Layer, columns []settingColumn) SettingValues {
	row := SettingValues{
		Directive: directive,
		Values:    map[string]*string{},
		SetBy:     map[string]string{},
		Global:    global.setting(directive),
		Layers:    map[string]*string{},
	}

	for _, col := range columns {
		row.Values[col.minor] = valueOf(col.php, directive)
		row.SetBy[col.minor] = setBy(directive, col.layer.Settings, global.Settings)
		row.Layers[col.minor] = valueOf(col.layer.Settings, directive)
	}

	return row
}

// setBy returns who sets name, a directive or an extension, in a version: the
// layer of the version, the global layer, or neither. version and global are
// the table of name in each.
func setBy[V any](name string, version, global map[string]V) string {
	if _, set := version[name]; set {
		return SettingFromVersion
	}

	if _, set := global[name]; set {
		return SettingFromGlobal
	}

	return SettingFromBase
}
