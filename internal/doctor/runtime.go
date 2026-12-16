package doctor

import (
	"path/filepath"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/platform"
)

// vcRuntime checks that the VC++ runtime of Windows serves the php.exe of
// every installed version, as PHP compares them at startup. It is skipped
// when no version is installed. A problem names the versions that need a
// newer runtime, the newest runtime that they need, and the one that Windows
// has, or none.
func (s *Service) vcRuntime() Result {
	const id = "vc_runtime"

	minors, err := s.home.Installed()
	if err != nil {
		return failed(id, err)
	}

	if len(minors) == 0 {
		return skip(id, say("no_versions"))
	}

	var (
		old       []string
		needed    platform.LinkerVersion
		installed platform.LinkerVersion
	)

	for _, minor := range minors {
		runtime, err := s.opts.CheckVCRuntime(filepath.Join(s.home.VersionsDir(), minor, "php.exe"))
		if err != nil {
			return failed(id, err)
		}

		installed = runtime.Installed

		if runtime.Enough {
			continue
		}

		old = append(old, minor)

		if newerRuntime(runtime.Needed, needed) {
			needed = runtime.Needed
		}
	}

	if len(old) == 0 {
		return pass(id, say("vc_runtime_ok", installed.String())).withDatum(value(installed.String()))
	}

	hint := say("vc_runtime_hint", s.opts.VCRuntimeURL)
	if installed == (platform.LinkerVersion{}) {
		return problem(id, say("vc_runtime_missing", needed.String(), console.List(old)), hint, old)
	}

	message := say("vc_runtime_old", installed.String(), needed.String(), console.List(old))

	return problem(id, message, hint, old).withDatum(say("vc_runtime_old_datum", installed.String()))
}

// newerRuntime reports whether the runtime a is newer than b.
func newerRuntime(a, b platform.LinkerVersion) bool {
	if a.Major != b.Major {
		return a.Major > b.Major
	}

	return a.Minor > b.Minor
}
