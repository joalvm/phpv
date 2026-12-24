package phpini

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

// EffectiveState is what a version does with an extension, once its layer
// and the global layer are merged over the DLLs of its build.
type EffectiveState string

// The effective states of an extension in a version.
const (
	// EffectiveOn is an extension that the version loads.
	EffectiveOn EffectiveState = "on"
	// EffectiveOff is an extension that the version has and does not load.
	EffectiveOff EffectiveState = "off"
	// EffectiveMissing is an extension that the version has no DLL for,
	// whatever its layers say.
	EffectiveMissing EffectiveState = "missing"
)

// ExtensionMatrix is the extensions against the layers, which phpv ext
// list prints and its --json document is.
type ExtensionMatrix struct {
	// Versions are the columns after the global layer: the installed
	// versions sorted as numbers, or the one version that was asked for.
	Versions []string `json:"versions"`
	// Extensions are the rows, sorted by name.
	Extensions []ExtensionRow `json:"extensions"`
}

// ExtensionRow is one extension in every layer.
type ExtensionRow struct {
	// Name is the extension, like gd for php_gd.dll.
	Name string `json:"name"`
	// Global is what the global layer says: on, off or inherit.
	Global ExtensionState `json:"global"`
	// Layers is what the layer of each column version says.
	Layers map[string]ExtensionState `json:"layers"`
	// Effective is what each column version does with the extension.
	Effective map[string]EffectiveState `json:"effective"`
}

// column is one version of the matrix: its layer and the extensions that
// its build holds.
type column struct {
	minor string
	layer Layer
	dlls  map[string]extensionKind
}

// ExtensionMatrix returns the matrix of extensions of the installed
// versions, or of version alone when it is not empty, which must be
// installed. It runs no PHP: it reads the layers and the DLLs.
func (s *Service) ExtensionMatrix(version string) (ExtensionMatrix, error) {
	_, builds, err := s.target(version)
	if err != nil {
		return ExtensionMatrix{}, err
	}

	global, err := ReadLayer(s.home.GlobalLayerPath())
	if err != nil {
		return ExtensionMatrix{}, err
	}

	columns := make([]column, 0, len(builds))
	minors := make([]string, 0, len(builds))

	for _, b := range builds {
		col, err := s.readColumn(b)
		if err != nil {
			return ExtensionMatrix{}, err
		}

		columns = append(columns, col)
		minors = append(minors, b.minor)
	}

	return ExtensionMatrix{Versions: minors, Extensions: extensionRows(global, columns)}, nil
}

// readColumn reads the layer and the DLLs of the version b.
func (s *Service) readColumn(b build) (column, error) {
	path, err := s.home.LayerPath(b.minor)
	if err != nil {
		return column{}, err
	}

	layer, err := ReadLayer(path)
	if err != nil {
		return column{}, err
	}

	dlls, err := readDLLs(b.extDir())
	if errors.Is(err, fs.ErrNotExist) {
		// A folder without ext has no extension at all.
		dlls, err = map[string]extensionKind{}, nil
	}

	return column{minor: b.minor, layer: layer, dlls: dlls}, err
}

// extensionRows returns a row for each name that a DLL of a column or a
// layer holds, sorted by name.
func extensionRows(global Layer, columns []column) []ExtensionRow {
	names := map[string]bool{}

	for name := range global.Extensions {
		names[name] = true
	}

	for _, col := range columns {
		for name := range col.layer.Extensions {
			names[name] = true
		}

		for name := range col.dlls {
			names[name] = true
		}
	}

	rows := make([]ExtensionRow, 0, len(names))

	for _, name := range slices.Sorted(maps.Keys(names)) {
		row := ExtensionRow{
			Name:      name,
			Global:    layerState(global, name),
			Layers:    map[string]ExtensionState{},
			Effective: map[string]EffectiveState{},
		}

		for _, col := range columns {
			own := layerState(col.layer, name)
			row.Layers[col.minor] = own
			row.Effective[col.minor] = col.effective(name, own, row.Global)
		}

		rows = append(rows, row)
	}

	return rows
}

// layerState returns what layer says of the extension name.
func layerState(layer Layer, name string) ExtensionState {
	on, present := layer.Extensions[name]

	switch {
	case !present:
		return ExtensionInherit
	case on:
		return ExtensionOn
	default:
		return ExtensionOff
	}
}

// effective returns what the version of c does with the extension name,
// whose layer says own and whose global layer says global.
func (c column) effective(name string, own, global ExtensionState) EffectiveState {
	if _, has := c.dlls[name]; !has {
		return EffectiveMissing
	}

	if layersTurnOn(own, global) {
		return EffectiveOn
	}

	return EffectiveOff
}

// layersTurnOn reports whether the layers turn an extension on: its version
// layer says own, which is on, or inherit with the global layer saying
// global, on.
func layersTurnOn(own, global ExtensionState) bool {
	return own == ExtensionOn || (own == ExtensionInherit && global == ExtensionOn)
}

// SettingMatrix is the settings against the layers, which phpv ini list
// prints and its --json document is.
type SettingMatrix struct {
	// Versions are the columns after the global layer: the installed
	// versions sorted as numbers, or the one version that was asked for.
	Versions []string `json:"versions"`
	// EffectiveVersion is the version whose PHP gives the effective value
	// of each row: the one that was asked for or else the active one. It
	// is nil when there is none, and then no row has an effective value.
	EffectiveVersion *string `json:"effective_version"`
	// Settings are the rows, sorted by directive.
	Settings []SettingRow `json:"settings"`
	// Notices name the versions whose php.ini is late. phpv ini list fills
	// them in.
	Notices []Notice `json:"notices"`
}

// SettingRow is one directive in every layer.
type SettingRow struct {
	// Directive is the name, like memory_limit.
	Directive string `json:"directive"`
	// Global is the value the global layer gives, or nil when it inherits.
	Global *string `json:"global"`
	// Layers is the value that the layer of each column version gives, or
	// nil when it inherits.
	Layers map[string]*string `json:"layers"`
	// Effective is the value that the PHP of the effective version uses,
	// or nil when it does not know the directive.
	Effective *string `json:"effective"`
	// Known is true when the PHP of at least one column version knows the
	// directive. It is left out of the document of phpv ini list.
	Known bool `json:"-"`
	// Order is the place of the directive in the files of the layers: the
	// ones of the global layer first, then what each column version adds. The
	// directives that no file lists share the place after the last. The rows
	// are sorted by name, and the document of phpv ini list does not hold it.
	Order int `json:"-"`
}

// SettingMatrixRequest says which matrix of settings to read.
type SettingMatrixRequest struct {
	// Version is the one installed version to put in the columns, or ""
	// for every installed version.
	Version string
	// Changed keeps only the directives that a layer sets, and not the
	// ones that a PHP knows.
	Changed bool
	// Text keeps the directives whose name holds it, in any case.
	Text string
}

// settingColumn is one version of the matrix of settings: its layer, the
// directives that the file of the layer lists in order, and the settings that
// its PHP knows.
type settingColumn struct {
	minor string
	layer Layer
	keys  []string
	php   map[string]string
}

// SettingMatrix returns the matrix of settings of the installed versions,
// or of req.Version alone when it is not empty, which must be installed. It
// runs the PHP of each column version once, with its php.ini, or with none
// when it has none; a PHP that does not run is a *PHPError.
func (s *Service) SettingMatrix(ctx context.Context, req SettingMatrixRequest) (SettingMatrix, error) {
	_, builds, err := s.target(req.Version)
	if err != nil {
		return SettingMatrix{}, err
	}

	global, globalKeys, err := readOrderedLayer(s.home.GlobalLayerPath())
	if err != nil {
		return SettingMatrix{}, err
	}

	columns := make([]settingColumn, 0, len(builds))
	minors := make([]string, 0, len(builds))

	for _, b := range builds {
		col, err := s.readSettingColumn(ctx, b)
		if err != nil {
			return SettingMatrix{}, err
		}

		columns = append(columns, col)
		minors = append(minors, b.minor)
	}

	index, err := s.effectiveIndex(req.Version, columns)
	if err != nil {
		return SettingMatrix{}, err
	}

	var effective *settingColumn
	if index >= 0 {
		effective = &columns[index]
	}

	order := settingOrder(globalKeys, columns)

	matrix := SettingMatrix{Versions: minors, Settings: settingRows(req, global, columns, effective, order), Notices: []Notice{}}
	if effective != nil {
		matrix.EffectiveVersion = &effective.minor
	}

	return matrix, nil
}

// readSettingColumn reads the layer of the version b and asks its PHP.
func (s *Service) readSettingColumn(ctx context.Context, b build) (settingColumn, error) {
	path, err := s.home.LayerPath(b.minor)
	if err != nil {
		return settingColumn{}, err
	}

	layer, keys, err := readOrderedLayer(path)
	if err != nil {
		return settingColumn{}, err
	}

	php, err := b.settings(ctx)

	return settingColumn{minor: b.minor, layer: layer, keys: keys, php: php}, err
}

// effectiveIndex returns the position in columns of the version that gives
// the effective values: version, or else the active one. It returns -1
// when there is none, or when the active one is not a column.
func (s *Service) effectiveIndex(version string, columns []settingColumn) (int, error) {
	minor, err := s.versionOrActive(version)
	if err != nil {
		return -1, err
	}

	return slices.IndexFunc(columns, func(col settingColumn) bool { return col.minor == minor }), nil
}

// settingRows returns a row for each directive that req keeps, sorted by
// name.
func settingRows(req SettingMatrixRequest, global Layer, columns []settingColumn, effective *settingColumn, order map[string]int) []SettingRow {
	rows := []SettingRow{}

	for _, name := range settingNames(req, global, columns) {
		row := SettingRow{Directive: name, Global: valueOf(global.Settings, name), Layers: map[string]*string{}, Order: placeOf(order, name)}

		for _, col := range columns {
			row.Layers[col.minor] = valueOf(col.layer.Settings, name)
		}

		if effective != nil {
			row.Effective = valueOf(effective.php, name)
		}

		row.Known = slices.ContainsFunc(columns, func(col settingColumn) bool {
			_, found := col.php[name]

			return found
		})

		rows = append(rows, row)
	}

	return rows
}

// settingNames returns, sorted, the directives that req keeps: those that
// a layer sets and, unless req.Changed, those that the PHP of a column
// knows, filtered by req.Text.
func settingNames(req SettingMatrixRequest, global Layer, columns []settingColumn) []string {
	names := map[string]bool{}

	for name := range global.Settings {
		names[name] = true
	}

	for _, col := range columns {
		for name := range col.layer.Settings {
			names[name] = true
		}

		if !req.Changed {
			for name := range col.php {
				names[name] = true
			}
		}
	}

	text := strings.ToLower(req.Text)

	return slices.DeleteFunc(slices.Sorted(maps.Keys(names)), func(name string) bool {
		return !strings.Contains(strings.ToLower(name), text)
	})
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
