package phpini

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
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
