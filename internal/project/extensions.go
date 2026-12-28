package project

import (
	"cmp"
	"context"
	"slices"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/phpini"
)

// State is what the machine says of an extension that a project asks for,
// before the run.
type State string

// The states of an extension, which the field state of the document says as
// written here. Pending, Active, OffInVersion, NotLoaded and Missing are the
// ones that the box of extensions has, in its order.
const (
	// BuiltIn is an extension that the PHP builds in: it needs no DLL.
	BuiltIn State = "built_in"
	// Pending is an extension that the build has a DLL for and the settings
	// of the PHP do not turn on, without those of its version turning it off,
	// or that they turn on and the php.ini, late, does not load yet.
	Pending State = "pending"
	// Active is an extension that the settings of the PHP turn on.
	Active State = "active"
	// OffInVersion is an extension that the settings of the version turn off.
	OffInVersion State = "off_in_version"
	// NotLoaded is an extension that the settings turn on, or the php.ini
	// asks for, whose DLL the build has and that PHP does not load.
	NotLoaded State = "not_loaded"
	// Missing is an extension that the build has no DLL for.
	Missing State = "missing"
)

// rank orders the states of the box of extensions.
func (s State) rank() int {
	return slices.Index([]State{Pending, Active, OffInVersion, NotLoaded, Missing}, s)
}

// Extension is an extension that the project asks for.
type Extension struct {
	// Name is the name of its DLL, like gd.
	Name string `json:"name"`
	// State is what the machine says of it before the run.
	State State `json:"state"`
	// RequiredBy are who asks for it: composer.json, the packages, and
	// composer.lock, in that order.
	RequiredBy []string `json:"required_by"`

	// Layer is what the column of the settings says of it: on when the
	// settings of the PHP turn it on, and otherwise what those of its version
	// say.
	Layer phpini.ExtensionState `json:"-"`
}

// loading is what the PHP of a version does with each extension, and where the
// layers leave it.
type loading struct {
	minor string
	// loaded is what PHP does with each extension that it has a trace of.
	loaded map[string]phpini.LoadState
	// rows are the extensions of the matrix of the layers.
	rows map[string]phpini.ExtensionRow
	// unwritten are the extensions that the settings turn on and the php.ini,
	// late, does not load yet.
	unwritten map[string]bool
}

// loading reads what the PHP of minor does with the extensions, by running it
// with and without its php.ini, and where the layers leave them. A PHP that
// does not run is a *phpini.PHPError.
func (s *Service) loading(ctx context.Context, minor string) (loading, error) {
	found := loading{minor: minor, loaded: map[string]phpini.LoadState{}}

	loaded, err := s.ini.LoadedExtensions(ctx, minor)
	if err != nil {
		return found, err
	}

	for _, row := range loaded.Extensions {
		found.loaded[row.Name] = row.States[minor]
	}

	if found.rows, err = s.rows(minor); err != nil {
		return found, err
	}

	found.unwritten, err = s.ini.Unwritten(minor)

	return found, err
}

// extensions returns what l says of each extension that p asks for, sorted by
// name, and none, never nil, when it asks for none. One that the build has no
// DLL for is left out when Composer accepts the project without it: it lacks
// nothing.
func (l loading) extensions(p composer.Project) []Extension {
	extensions := make([]Extension, 0, len(p.Extensions))

	for _, asked := range p.Extensions {
		state, layer := l.state(asked.Name)
		if state != Missing || !asked.Provided {
			extensions = append(extensions, Extension{Name: asked.Name, State: state, RequiredBy: asked.RequiredBy, Layer: layer})
		}
	}

	return extensions
}

// state returns where the extension name stands, and what the column of the
// settings says of it. What PHP loads wins over what the settings say.
func (l loading) state(name string) (State, phpini.ExtensionState) {
	var state State

	var layer phpini.ExtensionState

	if row, found := l.rows[name]; found && row.Effective[l.minor] != phpini.EffectiveMissing {
		state, layer = bySettings(row, l.minor)
	}

	switch l.loaded[name] {
	case phpini.LoadBuiltIn:
		return BuiltIn, ""
	case phpini.LoadActive:
		return Active, layer
	case phpini.LoadNotLoaded:
		if !l.unwritten[name] {
			return NotLoaded, layer
		}
	case phpini.LoadOff, phpini.LoadMissing, phpini.LoadAbsent:
	}

	return unloaded(state, l.unwritten[name]), layer
}

// unloaded returns the state of an extension that PHP does not load, which
// state says by the layers, or "" for one that has no DLL. unwritten says that
// the settings turn it on and the php.ini, late, does not yet.
func unloaded(state State, unwritten bool) State {
	switch {
	case state == "":
		return Missing
	case state != Active:
		return state
	case unwritten:
		return Pending
	default:
		return NotLoaded
	}
}

// rows returns the row of each extension of the matrix of minor, by its name.
func (s *Service) rows(minor string) (map[string]phpini.ExtensionRow, error) {
	matrix, err := s.ini.ExtensionMatrix(minor)
	if err != nil {
		return nil, err
	}

	rows := make(map[string]phpini.ExtensionRow, len(matrix.Extensions))
	for _, row := range matrix.Extensions {
		rows[row.Name] = row
	}

	return rows, nil
}

// bySettings returns the state of an extension that the build of minor has a
// DLL for, and what the column of the settings says of it. The run writes the
// settings of that version, which win over those of every version: only they
// keep an extension off.
func bySettings(row phpini.ExtensionRow, minor string) (State, phpini.ExtensionState) {
	switch {
	case row.Effective[minor] == phpini.EffectiveOn:
		return Active, phpini.ExtensionOn
	case row.Layers[minor] == phpini.ExtensionOff:
		return OffInVersion, phpini.ExtensionOff
	default:
		return Pending, row.Layers[minor]
	}
}

// rowsOf returns the extensions that the box lists: the ones that the PHP
// does not build in, sorted by state, in the order of the table, and then by
// name.
func rowsOf(extensions []Extension) []Extension {
	rows := slices.DeleteFunc(slices.Clone(extensions), func(e Extension) bool { return e.State == BuiltIn })

	slices.SortStableFunc(rows, func(a, b Extension) int {
		return cmp.Or(cmp.Compare(a.State.rank(), b.State.rank()), cmp.Compare(a.Name, b.Name))
	})

	return rows
}

// rows returns the rows of the table of r, in the order of rowsOf.
func (r Report) rows() []Extension {
	return rowsOf(r.Extensions)
}
