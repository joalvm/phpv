package phpini

import "context"

// DirectiveRequest asks to set or unset one directive in one layer.
type DirectiveRequest struct {
	// Version is the minor version whose layer changes, or "" for the
	// global layer.
	Version string
	// Directive is the name, like memory_limit, as the user typed it.
	Directive string
	// Value is what SetDirective writes, as the user typed it, the empty
	// value included. UnsetDirective ignores it.
	Value string
	// Force overwrites a php.ini that was edited by hand.
	Force bool
}

// SetDirective gives the directive of req its value in its layer, and
// regenerates the php.ini of every version the layer reaches. It holds the
// lock of the phpv folder from the first read of the layer to the last
// write.
//
// A layer that already holds the value is left as it is. The php.ini of a
// version that the layers now render differently, as a rename that failed
// leaves it, or that the version lacks, is still regenerated; the ones that
// match are not touched. A php.ini that was edited by hand is regenerated
// only with Force.
// Before it writes, it asks the PHP of each version that the
// layer reaches which directives it knows. When at least one version is
// installed and none knows the directive, the Writing carries a
// NoticeDirectiveUnknown and the write goes on. A PHP that does not run
// stops it with a *PHPError, before any write.
//
// A name with something other than letters, digits, _, . and - is a
// *NameError. extension_dir is a *ReservedError, extension and
// zend_extension, in any case, are an *ExtensionDirectiveError, and a value
// with a line break or a double quote is a *ValueError.
func (s *Service) SetDirective(ctx context.Context, req DirectiveRequest) (Writing, error) {
	if err := checkDirective(req.Directive, req.Value); err != nil {
		return Writing{}, err
	}

	return withLock(ctx, s, func() (Writing, error) { return s.noteDamaged(s.changeDirective(ctx, req, &req.Value)) })
}

// UnsetDirective takes the directive of req out of its layer, so it
// inherits from a weaker layer, and regenerates the php.ini of every
// version the layer reaches. A layer that lacks the directive is left as it
// is, and only the php.ini that the layers render differently, or that a
// version lacks, are regenerated, as SetDirective does.
func (s *Service) UnsetDirective(ctx context.Context, req DirectiveRequest) (Writing, error) {
	if !namePattern.MatchString(req.Directive) {
		return Writing{}, &NameError{Name: req.Directive}
	}

	return withLock(ctx, s, func() (Writing, error) { return s.noteDamaged(s.changeDirective(ctx, req, nil)) })
}

// checkDirective returns the error of a directive and a value that no
// layer can hold, before anything is read.
func checkDirective(directive, value string) error {
	if !namePattern.MatchString(directive) {
		return &NameError{Name: directive}
	}

	if directive == extensionDir {
		return &ReservedError{Directive: directive}
	}

	if loadsExtension(directive) {
		return &ExtensionDirectiveError{Directive: directive}
	}

	if err := checkSettingText(value); err != nil {
		return &ValueError{Directive: directive, Err: err}
	}

	return nil
}

// changeDirective is SetDirective, or UnsetDirective when value is nil,
// with the lock held and the request checked.
func (s *Service) changeDirective(ctx context.Context, req DirectiveRequest, value *string) (Writing, error) {
	path, targets, err := s.target(req.Version)
	if err != nil {
		return Writing{}, err
	}

	layer, unwritten, err := startingLayer(path, req.Version, len(targets))
	if err != nil {
		return Writing{}, err
	}

	writing := newWriting(req.Version)

	if saysDirective(layer, req.Directive, value) {
		writing.Unchanged = append(writing.Unchanged, req.Directive)

		return s.refreshed(ctx, writing, req.Version, req.Force)
	}

	writing.Changed = append(writing.Changed, ChangedName{
		Kind: KindSetting, Name: req.Directive, Value: value, Old: layer.setting(req.Directive),
	})

	if value != nil {
		if writing.Notices, err = s.unknownNotices(ctx, targets, req); err != nil {
			return Writing{}, err
		}
	}

	if unwritten {
		if _, err := s.EnsureGlobalLayer(); err != nil {
			return Writing{}, err
		}
	}

	change := Change{Version: req.Version, Edits: []Edit{directiveEdit(req.Directive, value)}}
	result, err := s.apply(ctx, []Change{change}, ApplyOptions{Force: req.Force})
	writing.addVersions(result)

	return writing, err
}

// saysDirective reports whether layer already says what a change asks of
// directive: the value, or, when value is nil, nothing.
func saysDirective(layer Layer, directive string, value *string) bool {
	current, present := layer.Settings[directive]
	if value == nil {
		return !present
	}

	return present && current == *value
}

// directiveEdit returns the edit that gives directive its value, or takes
// it out of the layer when value is nil.
func directiveEdit(directive string, value *string) Edit {
	if value == nil {
		return RemoveSetting{Directive: directive}
	}

	return SetSetting{Directive: directive, Value: *value}
}

// unknownNotices asks the PHP of each of targets for its settings, and
// returns a NoticeDirectiveUnknown when there is a version and none knows
// the directive of req. It asks every version, so a PHP that does not run
// stops the change whatever the others say.
func (s *Service) unknownNotices(ctx context.Context, targets []build, req DirectiveRequest) ([]Notice, error) {
	known := false

	for _, b := range targets {
		settings, err := b.settings(ctx)
		if err != nil {
			return nil, err
		}

		if _, found := settings[req.Directive]; found {
			known = true
		}
	}

	if len(targets) == 0 || known {
		return []Notice{}, nil
	}

	return []Notice{{Code: NoticeDirectiveUnknown, Name: req.Directive, Version: req.Version}}, nil
}
