package phpini

import (
	"context"
	"maps"
	"slices"

	"github.com/joalvm/phpv/internal/phpexec"
)

// LoadState is what the PHP of a version does with an extension. The text of
// each state is its value in the --json document.
type LoadState string

// The states of an extension in a version, in the order that phpv checks
// them: an extension has the first one that holds.
const (
	// LoadBuiltIn is an extension that php -n -m lists: the build holds it.
	LoadBuiltIn LoadState = "built_in"
	// LoadActive is an extension that php -m lists with the php.ini of the
	// version, and the build does not hold.
	LoadActive LoadState = "active"
	// LoadNotLoaded is an extension that the php.ini of the version asks for
	// and whose DLL the build has, which PHP does not load.
	LoadNotLoaded LoadState = "not_loaded"
	// LoadOff is an extension whose DLL the build has, and that its php.ini
	// does not ask for, even when the layers turn it on and the php.ini is
	// late (see Service.Stale).
	LoadOff LoadState = "off"
	// LoadMissing is an extension that the layers turn on and the build has
	// no DLL for.
	LoadMissing LoadState = "missing"
	// LoadAbsent is an extension that the version has no trace of.
	LoadAbsent LoadState = "absent"
)

// LoadedExtensions is what the PHP of each installed version does with each
// extension, which phpv ext list prints and its --json document is.
type LoadedExtensions struct {
	// Versions are the columns: the installed versions sorted as numbers,
	// or the one version that was asked for.
	Versions []string `json:"versions"`
	// Loaded is how many extensions each version loads: the ones that are
	// built in or active.
	Loaded map[string]int `json:"loaded"`
	// Extensions are the rows, sorted by name.
	Extensions []LoadedRow `json:"extensions"`
	// Notices name the versions whose php.ini is late. phpv ext list fills
	// them in.
	Notices []Notice `json:"notices"`
}

// LoadedRow is one extension in every version.
type LoadedRow struct {
	// Name is the extension, as its DLL is named: gd for php_gd.dll.
	Name string `json:"name"`
	// States is what the PHP of each version does with the extension.
	States map[string]LoadState `json:"states"`
	// SetBy is SettingFromVersion, SettingFromGlobal or SettingFromBase, by
	// column version: who says whether that PHP turns the extension on.
	SetBy map[string]string `json:"set_by"`
	// Global is what the settings of every version say of the extension, or
	// nil when they say nothing.
	Global *bool `json:"global"`
}

// reading is what one version holds of its extensions: its layer and its
// DLLs, and the modules that its PHP lists.
type reading struct {
	column

	// builtIn are the modules that php -n -m lists.
	builtIn map[string]bool
	// loads are the modules that php -m lists with the php.ini of the
	// version. It has none when the version has no php.ini.
	loads map[string]bool
	// asks are the extensions that the php.ini of the version loads by name.
	asks map[string]bool
}

// LoadedExtensions returns what the PHP of each installed version does with
// each extension, or of version alone when it is not empty, which must be
// installed. It runs each PHP once or twice: for what its build holds, and,
// when the version has a php.ini, for what it loads. A PHP that does not run
// is a *PHPError, and there is no document. With no version installed it
// runs no PHP and has no version and no row.
func (s *Service) LoadedExtensions(ctx context.Context, version string) (LoadedExtensions, error) {
	_, builds, err := s.target(version)
	if err != nil {
		return LoadedExtensions{}, err
	}

	if len(builds) == 0 {
		return emptyLoaded(), nil
	}

	global, err := ReadLayer(s.home.GlobalLayerPath())
	if err != nil {
		return LoadedExtensions{}, err
	}

	readings := make([]reading, 0, len(builds))

	for _, b := range builds {
		r, err := s.readLoading(ctx, b)
		if err != nil {
			return LoadedExtensions{}, err
		}

		readings = append(readings, r)
	}

	return loadedDocument(global, readings), nil
}

// emptyLoaded returns the document of no version: JSON prints its three
// members as an empty array, object and array.
func emptyLoaded() LoadedExtensions {
	return LoadedExtensions{Versions: []string{}, Loaded: map[string]int{}, Extensions: []LoadedRow{}, Notices: []Notice{}}
}

// readLoading reads the layer and the DLLs of the version b, and runs its PHP
// for the modules that its build holds and, when it has a php.ini, for the
// ones that it loads with it.
func (s *Service) readLoading(ctx context.Context, b build) (reading, error) {
	col, err := s.readColumn(b)
	if err != nil {
		return reading{}, err
	}

	r := reading{column: col, loads: map[string]bool{}}

	if r.builtIn, err = modulesOf(ctx, b, ""); err != nil {
		return reading{}, err
	}

	ini, err := b.existingIni()
	if err != nil || ini == "" {
		return r, err
	}

	text, _, err := b.currentIni()
	if err != nil {
		return reading{}, err
	}

	r.asks = readIni(text).extensions
	r.loads, err = modulesOf(ctx, b, ini)

	return r, err
}

// modulesOf returns the modules that the PHP of b lists with the php.ini at
// ini, or with none when ini is "", each as the name of its DLL. A PHP that
// does not run is a *PHPError.
func modulesOf(ctx context.Context, b build, ini string) (map[string]bool, error) {
	modules, err := b.php().Modules(ctx, ini)
	if err != nil {
		return nil, &PHPError{Version: b.minor, Err: err}
	}

	return phpexec.ExtensionNames(modules), nil
}

// loadedDocument returns the document of readings, the version columns that
// were read, over the global layer.
func loadedDocument(global Layer, readings []reading) LoadedExtensions {
	doc := emptyLoaded()

	for _, r := range readings {
		doc.Versions = append(doc.Versions, r.minor)
		doc.Loaded[r.minor] = 0
	}

	for _, name := range loadedNames(global, readings) {
		row := LoadedRow{Name: name, States: map[string]LoadState{}, SetBy: map[string]string{}}

		if on, said := global.Extensions[name]; said {
			row.Global = &on
		}

		for _, r := range readings {
			state := r.state(name, global)
			row.States[r.minor] = state
			row.SetBy[r.minor] = setBy(name, r.layer.Extensions, global.Extensions)

			if state == LoadBuiltIn || state == LoadActive {
				doc.Loaded[r.minor]++
			}
		}

		doc.Extensions = append(doc.Extensions, row)
	}

	return doc
}

// loadedNames returns the names with a row, sorted: every name that some
// version builds in, loads or has the DLL of, and every name that the global
// layer or a version layer turns on.
func loadedNames(global Layer, readings []reading) []string {
	names := map[string]bool{}

	addTrue := func(layer Layer) {
		for name, on := range layer.Extensions {
			if on {
				names[name] = true
			}
		}
	}

	addTrue(global)

	for _, r := range readings {
		addTrue(r.layer)
		maps.Copy(names, r.builtIn)
		maps.Copy(names, r.loads)

		for name := range r.dlls {
			names[name] = true
		}
	}

	return slices.Sorted(maps.Keys(names))
}

// state returns what the PHP of the version of r does with the extension
// name, over the global layer: the first state that holds.
func (r reading) state(name string, global Layer) LoadState {
	_, hasDLL := r.dlls[name]
	turnedOn := layersTurnOn(layerState(r.layer, name), layerState(global, name))

	switch {
	case r.builtIn[name]:
		return LoadBuiltIn
	case r.loads[name]:
		return LoadActive
	case hasDLL && r.asks[name]:
		return LoadNotLoaded
	case hasDLL:
		return LoadOff
	case turnedOn:
		return LoadMissing
	default:
		return LoadAbsent
	}
}
