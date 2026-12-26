package phpini

import (
	"time"

	"github.com/joalvm/phpv/internal/console"
)

// The kinds of what a writing command changes.
const (
	// KindExtension is an extension turned on, off or back to inherit.
	KindExtension = "extension"
	// KindSetting is a directive set or unset.
	KindSetting = "setting"
)

// The codes of the notices of a Writing.
const (
	// NoticeDLLMissing is an extension that a version has no DLL for, and
	// that a command turns off in its layer, turns on in every version, or
	// finds turned on there in a sync.
	NoticeDLLMissing = "dll_missing"
	// NoticeDirectiveUnknown is a directive set in a layer that no PHP the
	// change reaches knows. The layer gets it all the same, as an
	// extension that is not on yet may add it.
	NoticeDirectiveUnknown = "directive_unknown"
	// NoticeBuiltIn is an extension that the global layer turns off and a
	// version builds in: that version still loads it.
	NoticeBuiltIn = "built_in"
	// NoticeVersionDamaged is a change to the global layer while a version
	// is damaged: that version takes it once it is repaired.
	NoticeVersionDamaged = "version_damaged"
	// NoticeIniStale is a version whose php.ini does not have the settings
	// yet (see Service.Stale). It has no name.
	NoticeIniStale = "php_ini_stale"
)

// globalLayerName is the layer of a Writing that is the global one.
const globalLayerName = "global"

// Writing is what a writing command did, and the --json document it
// prints: the layer, what changed in it, what it already said, the
// versions whose php.ini was regenerated, and the notices. Every list is
// empty, never nil, so each prints as [].
type Writing struct {
	// Layer is "global", or the minor version whose layer changed.
	Layer string `json:"layer"`
	// Changed are the names the layer now says differently.
	Changed []ChangedName `json:"changed"`
	// Unchanged are the names the layer already said as asked.
	Unchanged []string `json:"unchanged"`
	// Versions are the versions whose php.ini was regenerated, sorted as
	// numbers, and none when nothing was written.
	Versions []RegeneratedVersion `json:"versions"`
	// Notices are what the user should know of and no error stops.
	Notices []Notice `json:"notices"`
}

// ChangedName is one name that a command changed in its layer.
type ChangedName struct {
	// Kind is KindExtension or KindSetting.
	Kind string `json:"kind"`
	// Name is the extension or the directive.
	Name string `json:"name"`
	// Value is on, off or inherit for an extension; for a setting, its
	// value, or nil, which prints as null, when it was unset.
	Value *string `json:"value"`
	// Old is the value that the layer had for a setting before the change,
	// or nil when it had none. The document does not hold it.
	Old *string `json:"-"`
}

// RegeneratedVersion is one version whose php.ini a command regenerated.
type RegeneratedVersion struct {
	// Version is the minor version, like 8.5.
	Version string `json:"version"`
	// Written is false for a version that kept its old php.ini after a
	// failed rename.
	Written bool `json:"written"`
	// Skipped are the extensions that the global layer turns on and the
	// version lacks.
	Skipped []string `json:"skipped"`
	// Backup is the file that keeps the php.ini edited by hand that the
	// command replaced, or nil, which prints as null, when there was none.
	Backup *string `json:"backup"`
	// BackupName is Backup as a path from the phpv folder. The document does
	// not hold it.
	BackupName string `json:"-"`
	// Error is why the version kept its old php.ini, and nil, which prints as
	// null, when it was written. The command words it with DiagnoseVersions,
	// in the language of the run.
	Error *console.Failure `json:"error"`
	// Took is how long PHP took to start cleanly with the new php.ini. The
	// document does not hold it.
	Took time.Duration `json:"-"`
}

// Notice is something a writing command tells the user next to its result.
type Notice struct {
	// Code is one of the codes above, or a code of the command that prints
	// the notice in its own document.
	Code string `json:"code"`
	// Name is the extension or directive the notice is about, or "" when it
	// is about the version alone.
	Name string `json:"name"`
	// Version is the minor version the notice is about, or "" when it is
	// about the global layer, as a notice of an unknown directive is.
	Version string `json:"version"`
}

// newWriting returns the Writing of a command on the layer of version, or
// on the global layer for "", with nothing done yet.
func newWriting(version string) Writing {
	layer := version
	if layer == "" {
		layer = globalLayerName
	}

	return Writing{
		Layer:     layer,
		Changed:   []ChangedName{},
		Unchanged: []string{},
		Versions:  []RegeneratedVersion{},
		Notices:   []Notice{},
	}
}

// addVersions notes the versions that result regenerated.
func (w *Writing) addVersions(result ApplyResult) {
	for _, version := range result.Versions {
		skipped := make([]string, 0, len(version.Skipped))
		for _, extension := range version.Skipped {
			skipped = append(skipped, extension.Extension)
		}

		w.Versions = append(w.Versions, RegeneratedVersion{
			Version: version.Version, Written: version.Written, Skipped: skipped, Took: version.Took,
			Backup: pathOrNil(version.Backup), BackupName: version.BackupName,
		})
	}
}

// pathOrNil returns path, or nil for "", as a document prints a file that may
// not be there.
func pathOrNil(path string) *string {
	if path == "" {
		return nil
	}

	return &path
}
