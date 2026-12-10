package phpini

import (
	"maps"
	"slices"
)

// SkippedExtension is an extension that the global layer turns on and a
// version lacks: that version gets every other extension, and a notice
// for this one.
type SkippedExtension struct {
	// Version is the minor version, like 8.5.
	Version string
	// Extension is the name of the extension, like opcache.
	Extension string
}

// mergeResult is what one version gets from the layers.
type mergeResult struct {
	// extensions maps each extension to load to how php.ini loads it.
	extensions map[string]extensionKind
	// settings maps each directive to its value.
	settings map[string]string
	// skipped are the extensions that the global layer turns on and the
	// version lacks, sorted by name.
	skipped []SkippedExtension
}

// merge returns what the version minor gets from the global layer, its
// own layer and dlls, the extensions of its ext folder. The version layer
// has the last word on each key. An extension that the version layer
// turns on and the version lacks is a *MissingDLLError: the user asked
// for it in that version alone.
func merge(minor string, global, version Layer, dlls map[string]extensionKind) (mergeResult, error) {
	result := mergeResult{
		extensions: map[string]extensionKind{},
		settings:   map[string]string{},
	}

	maps.Copy(result.settings, global.Settings)
	maps.Copy(result.settings, version.Settings)

	states := map[string]bool{}
	maps.Copy(states, global.Extensions)
	maps.Copy(states, version.Extensions)

	for _, name := range slices.Sorted(maps.Keys(states)) {
		if !states[name] {
			continue
		}

		kind, present := dlls[name]
		_, fromVersion := version.Extensions[name]

		switch {
		case present:
			result.extensions[name] = kind
		case fromVersion:
			return mergeResult{}, &MissingDLLError{Version: minor, Extension: name}
		default:
			result.skipped = append(result.skipped, SkippedExtension{Version: minor, Extension: name})
		}
	}

	return result, nil
}
