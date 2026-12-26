package project

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/phpexec"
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
	// Missing is an extension that the build has no DLL for.
	Missing State = "missing"
)

// rank orders the states of the table of extensions.
func (s State) rank() int {
	return slices.Index([]State{Pending, Active, OffInVersion, Missing}, s)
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

// extensions returns what the PHP of minor says of each extension that p
// asks for, sorted by name, and none, never nil, when it asks for none. One
// that the build has no DLL for is left out when Composer accepts the project
// without it: it lacks nothing.
// decide says where an extension that the build has a DLL for stands, by the
// layer that the run writes: stateOf for the global one, stateInLayer for the
// layer of minor.
func (s *Service) extensions(ctx context.Context, p composer.Project, minor string, decide stater) ([]Extension, error) {
	extensions := make([]Extension, 0, len(p.Extensions))
	if len(p.Extensions) == 0 {
		return extensions, nil
	}

	builtIn, err := s.builtIn(ctx, minor)
	if err != nil {
		return nil, err
	}

	rows, err := s.rows(minor)
	if err != nil {
		return nil, err
	}

	decide, err = s.pendingWhenUnwritten(minor, decide)
	if err != nil {
		return nil, err
	}

	for _, asked := range p.Extensions {
		extension := extensionOf(asked, builtIn, rows, minor, decide)
		if extension.State != Missing || !asked.Provided {
			extensions = append(extensions, extension)
		}
	}

	return extensions, nil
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

// extensionOf returns what the PHP of minor, which builds in builtIn and has
// the rows of its matrix, says of the extension that asked names.
func extensionOf(asked composer.Extension, builtIn map[string]bool, rows map[string]phpini.ExtensionRow, minor string, decide stater) Extension {
	extension := Extension{Name: asked.Name, State: Missing, RequiredBy: asked.RequiredBy}

	if builtIn[asked.Name] {
		extension.State = BuiltIn
	} else if row, found := rows[asked.Name]; found && row.Effective[minor] != phpini.EffectiveMissing {
		extension.State, extension.Layer = decide(row, minor)
	}

	return extension
}

// pendingWhenUnwritten returns decide, which holds as Pending an extension
// that the layers turn on and that the php.ini of minor, late, does not load
// yet: the run writes it.
func (s *Service) pendingWhenUnwritten(minor string, decide stater) (stater, error) {
	unwritten, err := s.ini.Unwritten(minor)

	return func(row phpini.ExtensionRow, minor string) (State, phpini.ExtensionState) {
		state, layer := decide(row, minor)
		if state == Active && unwritten[row.Name] {
			state = Pending
		}

		return state, layer
	}, err
}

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

// builtIn returns the names, by their DLL, of the extensions that the PHP of
// minor builds in. A PHP that does not run is a *phpini.PHPError.
func (s *Service) builtIn(ctx context.Context, minor string) (map[string]bool, error) {
	dir, err := s.home.VersionPath(minor)
	if err != nil {
		return nil, err
	}

	modules, err := phpexec.New(filepath.Join(dir, "php.exe")).WithWait(s.wait).Modules(ctx, "")
	if err != nil {
		return nil, &phpini.PHPError{Version: minor, Err: err}
	}

	return phpexec.ExtensionNames(modules), nil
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
