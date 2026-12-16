package phpini

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// LeftOutReason is why an entry of a hand-edited php.ini does not move
// into a layer.
type LeftOutReason string

const (
	// LeftOutReserved is extension_dir, which phpv sets itself.
	LeftOutReserved LeftOutReason = "reserved"
	// LeftOutRemoved is a directive that the hand edit took out: a layer
	// cannot take away what the base php.ini says.
	LeftOutRemoved LeftOutReason = "removed"
	// LeftOutPath is an extension given by its path, where a layer names
	// extensions by their DLL.
	LeftOutPath LeftOutReason = "path"
	// LeftOutSection is an entry of a [PATH=...] or [HOST=...] section,
	// which PHP applies only there.
	LeftOutSection LeftOutReason = "section"
	// LeftOutValue is a value with a double quote, a line break, a
	// character that is not UTF-8 or ${, which no layer holds, since phpv
	// never expands a variable.
	LeftOutValue LeftOutReason = "value"
	// LeftOutQuoted is a text in quotes that PHP reads as something else
	// without them, as the php.ini that phpv writes from a layer has it.
	LeftOutQuoted LeftOutReason = "quoted"
	// LeftOutName is a name that the layer format refuses.
	LeftOutName LeftOutReason = "name"
	// LeftOutDLLMissing is an extension, loaded by name, whose DLL the
	// version does not have in its ext folder: PHP could not load it, and
	// a layer cannot turn it on.
	LeftOutDLLMissing LeftOutReason = "dll_missing"
)

// LeftOut is one entry of a hand-edited php.ini that stays out of the
// layer, and why.
type LeftOut struct {
	// Name is the directive, the extension, or the path of an extension.
	Name string `json:"name"`
	// Reason is why it stays out.
	Reason LeftOutReason `json:"reason"`
}

// iniDiff is what a php.ini says beyond another one: what a layer can
// hold, and what stays out.
type iniDiff struct {
	// imported are the entries that move into the layer, as the layer
	// would say them: extensions first, then settings, each sorted.
	imported []ChangedName
	// leftOut are the entries that stay out, sorted by name.
	leftOut []LeftOut
}

// diffIni returns what current, the php.ini as it is, says that rendered,
// the php.ini that phpv renders from the layers, does not (Import, steps 2
// and 3): a new or changed directive with its value, an extension that
// appears as on and one that disappears as off. A directive that
// disappears, and every entry that no layer can hold, stay out. dlls are
// the extensions that the version has in its ext folder.
func diffIni(current, rendered iniFile, dlls map[string]extensionKind) iniDiff {
	diff := iniDiff{imported: []ChangedName{}, leftOut: []LeftOut{}}

	diff.diffExtensions(current, rendered, dlls)
	diff.diffDirectives(current, rendered)
	diff.diffPaths(current, rendered)
	diff.diffConditional(current, rendered)

	slices.SortStableFunc(diff.leftOut, func(a, b LeftOut) int { return strings.Compare(a.Name, b.Name) })

	return diff
}

// diffExtensions notes the extensions that current loads and rendered does
// not, and the other way round. dlls are the extensions that the version
// has: one that appears with no DLL stays out.
func (d *iniDiff) diffExtensions(current, rendered iniFile, dlls map[string]extensionKind) {
	for _, name := range unionNames(current.extensions, rendered.extensions) {
		now := current.extensions[name]
		if now == rendered.extensions[name] {
			continue
		}

		if reason := extensionLeftOut(name, now, dlls); reason != "" {
			d.leftOut = append(d.leftOut, LeftOut{Name: name, Reason: reason})

			continue
		}

		d.imported = append(d.imported, ChangedName{Kind: KindExtension, Name: name, Value: new(extensionState(now, true))})
	}
}

// extensionLeftOut returns why the extension name, which differs, stays
// out of the layer, or "" when it goes in. loaded is true for an extension
// that the php.ini loads and false for one that it dropped, and dlls are
// the extensions that the version has.
func extensionLeftOut(name string, loaded bool, dlls map[string]extensionKind) LeftOutReason {
	_, hasDLL := dlls[name]

	switch {
	case !namePattern.MatchString(name):
		return LeftOutName
	case loaded && !hasDLL:
		return LeftOutDLLMissing
	}

	return ""
}

// diffDirectives notes the directives whose value differs between current
// and rendered, and the ones that current lacks. phpv writes extension_dir
// itself, so a php.ini that has none, like one copied from the base, says
// nothing of its own.
func (d *iniDiff) diffDirectives(current, rendered iniFile) {
	for _, name := range unionNames(current.directives, rendered.directives) {
		value, has := current.directives[name]
		was, had := rendered.directives[name]

		same := has && had && value == was && current.unfit[name] == rendered.unfit[name]
		if same || name == extensionDir && !has {
			continue
		}

		if reason := cmp.Or(directiveLeftOut(name, value, has), current.unfit[name]); reason != "" {
			d.leftOut = append(d.leftOut, LeftOut{Name: name, Reason: reason})

			continue
		}

		d.imported = append(d.imported, ChangedName{Kind: KindSetting, Name: name, Value: new(value)})
	}
}

// directiveLeftOut returns why the directive name, which differs, stays out
// of the layer, or "" when it goes in. has is false for a directive that
// the php.ini lacks, and value is its value otherwise.
func directiveLeftOut(name, value string, has bool) LeftOutReason {
	switch {
	case name == extensionDir:
		return LeftOutReserved
	case !has:
		return LeftOutRemoved
	case !namePattern.MatchString(name):
		return LeftOutName
	case !isLayerValue(value):
		return LeftOutValue
	}

	return ""
}

// diffPaths notes the extensions that current loads by path and rendered
// does not.
func (d *iniDiff) diffPaths(current, rendered iniFile) {
	for _, path := range current.paths {
		if !slices.Contains(rendered.paths, path) {
			d.leftOut = append(d.leftOut, LeftOut{Name: path, Reason: LeftOutPath})
		}
	}
}

// diffConditional notes the entries of the conditional sections of current
// that rendered lacks, once for each name.
func (d *iniDiff) diffConditional(current, rendered iniFile) {
	var noted []string

	for _, entry := range current.conditional {
		if slices.Contains(rendered.conditional, entry) || slices.Contains(noted, entry.name) {
			continue
		}

		noted = append(noted, entry.name)
		d.leftOut = append(d.leftOut, LeftOut{Name: entry.name, Reason: LeftOutSection})
	}
}

// isLayerValue reports whether a layer can hold value: no double quote and
// no line break, as checkSettingText says, nothing but UTF-8, which a layer
// is written in, and no ${, which PHP would expand and phpv never does.
func isLayerValue(value string) bool {
	return checkSettingText(value) == nil && utf8.ValidString(value) && !strings.Contains(value, "${")
}
