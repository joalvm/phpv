package phpini

import (
	"context"
	"slices"
)

// extensionNotices returns the notices of req, whose names are names and
// whose plan is plan: those of its changes, and then a dll_missing notice for
// each name that it turns on in every version and one of them lacks, changed
// or not. For the layer of a version, a name that the version lacks is a
// *MissingDLLError, changed or not.
func extensionNotices(ctx context.Context, req ExtensionRequest, names []string, targets []build, plan extensionPlan) ([]Notice, error) {
	lacked, err := lacking(ctx, req.State, targets, names, plan.in)

	switch {
	case err != nil:
		return nil, err
	case req.Version != "" && len(lacked) > 0:
		return nil, &MissingDLLError{Version: req.Version, Extension: lacked[0].Name}
	case len(plan.edits) == 0:
		return lacked, nil
	}

	notices, err := changeNotices(req, targets, plan.in, plan.writing.Changed)

	return append(notices, lacked...), err
}

// lacking returns a dll_missing notice for each of targets and each of names
// that it neither has a DLL for nor builds in, by version and then in the
// order of names. Only turning on lacks a DLL: for any other state it returns
// none. It runs the PHP of targets for what they build in only when a DLL is
// missing and in does not hold that yet.
func lacking(ctx context.Context, state ExtensionState, targets []build, names []string, in builtIns) ([]Notice, error) {
	notices := []Notice{}
	if state != ExtensionOn {
		return notices, nil
	}

	for _, b := range targets {
		without, err := missingDLLNotices(b, names)
		if err != nil {
			return nil, err
		}

		notices = append(notices, without...)
	}

	if len(notices) > 0 && in.reached == 0 {
		var err error
		if in, err = readBuiltIns(ctx, targets); err != nil {
			return nil, err
		}
	}

	return slices.DeleteFunc(notices, func(notice Notice) bool {
		return slices.Contains(in.versions[notice.Name], notice.Version)
	}), nil
}

// omittedNotices returns the notices of w, the Writing of a sync, with a
// dll_missing notice for each extension that a version of w skips and that
// needed does not say for that version already. They take the place of the
// ones that turning the names on made, which needed holds.
func omittedNotices(w Writing, needed []NeedsPECL) []Notice {
	notices := slices.DeleteFunc(w.Notices, func(notice Notice) bool { return notice.Code == NoticeDLLMissing })

	for _, version := range w.Versions {
		for _, name := range version.Skipped {
			said := slices.ContainsFunc(needed, func(pecl NeedsPECL) bool {
				return pecl.Name == name && slices.Contains(pecl.Versions, version.Version)
			})
			if !said {
				notices = append(notices, Notice{Code: NoticeDLLMissing, Name: name, Version: version.Version})
			}
		}
	}

	return notices
}
