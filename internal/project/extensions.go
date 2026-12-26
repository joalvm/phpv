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
// written here. Pending, Active, OffInVersion and Missing are the ones that
// the table of extensions has, in its order.
const (
	// BuiltIn is an extension that the PHP builds in: it needs no DLL.
	BuiltIn State = "built_in"
	// Pending is an extension that the build has a DLL for and no layer
	// turns on, or that the layers turn on and the php.ini of the version,
	// late, does not load yet.
	Pending State = "pending"
	// Active is an extension that the layers turn on.
	Active State = "active"
	// OffInVersion is an extension that the global layer turns on, or would,
	// and the layer of the version turns off.
	OffInVersion State = "off_in_version"
	// NotLoaded is an extension that the settings turn on, or the php.ini
	// asks for, whose DLL the build has and that PHP does not load.
	NotLoaded State = "not_loaded"
	// Missing is an extension that the build has no DLL for.
	Missing State = "missing"
)

// rank orders the states of the table of extensions.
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

	// Layer is what the column of the layer says of it: the global one, or
	// the one of the version that was named.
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
	// decide says where an extension that the build has a DLL for stands, by
	// the layer that the run writes: stateOf for the global one, stateInLayer
	// for the layer of minor.
	decide stater
}

// loading reads what the PHP of minor does with the extensions, by running it
// with and without its php.ini, and where the layers leave them. A PHP that
// does not run is a *phpini.PHPError.
func (s *Service) loading(ctx context.Context, minor string, decide stater) (loading, error) {
	found := loading{minor: minor, loaded: map[string]phpini.LoadState{}, decide: decide}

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

// state returns where the extension name stands, and what the layer that the
// run writes says of it. What PHP loads wins over what the settings say.
func (l loading) state(name string) (State, phpini.ExtensionState) {
	var state State

	var layer phpini.ExtensionState

	if row, found := l.rows[name]; found && row.Effective[l.minor] != phpini.EffectiveMissing {
		state, layer = l.decide(row, l.minor)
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

// stater returns the state of an extension that the build of minor has a DLL
// for, and what the layer that the run writes says of it.
type stater func(row phpini.ExtensionRow, minor string) (State, phpini.ExtensionState)

// stateInLayer returns the state of an extension that the build of minor has
// a DLL for, in a run for the version that was named. The run writes the layer
// of that version, which wins over the global one, so an extension that is
// off is one that the run turns on, whichever layer says so. Its column says
// what the version gets from its layers.
func stateInLayer(row phpini.ExtensionRow, minor string) (State, phpini.ExtensionState) {
	if row.Effective[minor] == phpini.EffectiveOn {
		return Active, phpini.ExtensionOn
	}

	return Pending, row.Layers[minor]
}

// stateOf returns the state of an extension that the build of minor has a
// DLL for, in a run that writes the global layer, and what that layer says
// of it. The layers decide, and a version layer that turns off an extension
// that the global layer turns on is its own state.
func stateOf(row phpini.ExtensionRow, minor string) (State, phpini.ExtensionState) {
	switch {
	case row.Effective[minor] == phpini.EffectiveOn:
		return Active, row.Global
	case row.Layers[minor] == phpini.ExtensionOff:
		return OffInVersion, row.Global
	default:
		return Pending, row.Global
	}
}

// rowsOf returns the extensions that the table lists: the ones that the PHP
// does not build in, sorted by state, in the order of the table, and then by
// name.
func rowsOf(extensions []Extension) []Extension {
	rows := slices.DeleteFunc(slices.Clone(extensions), func(e Extension) bool { return e.State == BuiltIn })

	slices.SortStableFunc(rows, func(a, b Extension) int {
		return cmp.Or(cmp.Compare(a.State.rank(), b.State.rank()), cmp.Compare(a.Name, b.Name))
	})

	return rows
}

// rows returns the rows of the table of r. They are in the order of rowsOf,
// unless r was placed: then the extensions that were in the table keep the
// places they had in it, and any other one goes after them.
func (r Report) rows() []Extension {
	rows := rowsOf(r.Extensions)

	place := func(name string) int {
		if i := slices.Index(r.placed, name); i >= 0 {
			return i
		}

		return len(r.placed)
	}

	slices.SortStableFunc(rows, func(a, b Extension) int { return cmp.Compare(place(a.Name), place(b.Name)) })

	return rows
}

// Placed returns r with its table in the order of left, which holds where the
// user left a table over an earlier reading of the project: an extension that
// a change turned on stays where it was and does not jump to the place that its
// new state has, under the cursor of the user.
func (r Report) Placed(left Left) Report {
	r.placed = left.Order

	return r
}
