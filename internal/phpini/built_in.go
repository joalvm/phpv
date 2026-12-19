package phpini

import (
	"context"
	"slices"
)

// builtIns is what the PHP of each version that a change reaches builds in:
// for each extension, the versions that build it in, in the order of the
// builds. No layer turns such an extension on or off.
type builtIns struct {
	// reached is how many versions the change reaches.
	reached int
	// versions maps an extension to the versions that build it in.
	versions map[string][]string
}

// readBuiltIns runs the PHP of each of builds without a php.ini and returns
// what each one builds in. A PHP that does not run is a *PHPError.
func readBuiltIns(ctx context.Context, builds []build) (builtIns, error) {
	in := builtIns{reached: len(builds), versions: map[string][]string{}}

	for _, b := range builds {
		names, err := modulesOf(ctx, b, "")
		if err != nil {
			return builtIns{}, err
		}

		for name := range names {
			in.versions[name] = append(in.versions[name], b.minor)
		}
	}

	return in, nil
}

// everywhere reports whether every version that the change reaches builds
// the extension name in. A change that reaches no version has none.
func (in builtIns) everywhere(name string) bool {
	return in.reached > 0 && len(in.versions[name]) == in.reached
}

// settle checks a change of names to state against what the versions
// reached build in. Of unknown, the names that no installed version has a
// DLL for, the first one that no version reached builds in is an
// *UnknownExtensionError. Turning off a name that every version reached
// builds in is a *BuiltInError, whatever the layer says. Turning one on
// leaves it already active: it leaves the names that writing changes, with
// edits in their order.
func (in builtIns) settle(state ExtensionState, names, unknown []string, writing Writing, edits []Edit) (Writing, []Edit, error) {
	for _, name := range unknown {
		if len(in.versions[name]) == 0 {
			return Writing{}, nil, &UnknownExtensionError{Name: name}
		}
	}

	if state == ExtensionOff {
		for _, name := range names {
			if in.everywhere(name) {
				return Writing{}, nil, &BuiltInError{Versions: in.versions[name], Extension: name}
			}
		}
	}

	changed, kept := writing.Changed[:0:0], edits[:0:0]

	for i, name := range writing.Changed {
		if !in.everywhere(name.Name) {
			changed, kept = append(changed, name), append(kept, edits[i])

			continue
		}

		writing.Unchanged = append(writing.Unchanged, name.Name)
	}

	writing.Changed = changed

	return writing, kept, nil
}

// stayNotices returns a built_in notice for each version that builds in an
// extension of changed: turning it off leaves it active there.
func (in builtIns) stayNotices(changed []ChangedName) []Notice {
	notices := []Notice{}

	for _, name := range changed {
		for _, version := range in.versions[name.Name] {
			notices = append(notices, Notice{Code: NoticeBuiltIn, Name: name.Name, Version: version})
		}
	}

	return notices
}

// withoutBuiltIn returns skipped without the extensions that the PHP of b
// builds in, which it loads with no DLL. It runs that PHP only when skipped
// has an extension. A PHP that does not run is a *PHPError.
func (b build) withoutBuiltIn(ctx context.Context, skipped []SkippedExtension) ([]SkippedExtension, error) {
	if len(skipped) == 0 {
		return skipped, nil
	}

	names, err := modulesOf(ctx, b, "")
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(skipped, func(extension SkippedExtension) bool { return names[extension.Extension] }), nil
}
