package phpini

import (
	"maps"
	"slices"
)

// diffLayers returns every key that after says differently from before,
// whether it was added, changed or removed: the extensions first, then the
// settings, each in the order of its names. An extension that is gone
// inherits again, and a setting that is gone is nil, as unset says it.
func diffLayers(before, after Layer) []ChangedName {
	changed := []ChangedName{}

	for _, name := range unionNames(before.Extensions, after.Extensions) {
		was, hadIt := before.Extensions[name]
		now, hasIt := after.Extensions[name]

		if hadIt == hasIt && was == now {
			continue
		}

		changed = append(changed, ChangedName{Kind: KindExtension, Name: name, Value: new(extensionState(now, hasIt))})
	}

	for _, name := range unionNames(before.Settings, after.Settings) {
		was, hadIt := before.Settings[name]
		now, hasIt := after.Settings[name]

		if hadIt == hasIt && was == now {
			continue
		}

		change := ChangedName{Kind: KindSetting, Name: name, Old: before.setting(name)}
		if hasIt {
			change.Value = &now
		}

		changed = append(changed, change)
	}

	return changed
}

// extensionState returns what a layer says of an extension that it turns
// on or off, or leaves out, as the Writing names it.
func extensionState(on, present bool) string {
	switch {
	case !present:
		return string(ExtensionInherit)
	case on:
		return string(ExtensionOn)
	}

	return string(ExtensionOff)
}

// unionNames returns the names that a or b holds, once each, sorted.
func unionNames[V any](a, b map[string]V) []string {
	names := slices.Collect(maps.Keys(a))
	names = append(names, slices.Collect(maps.Keys(b))...)
	slices.Sort(names)

	return slices.Compact(names)
}
