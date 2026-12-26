package phpini

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"

	"github.com/joalvm/phpv/internal/console"
)

// Stale returns the versions among minors whose php.ini is behind the
// settings: it is missing, or phpv wrote it and its directives and extensions
// are no longer the ones that the layers give. A change of order, of comments
// or of the base php.ini does not count, and neither does a php.ini edited by
// hand, which holds an edit and is not late. It runs no PHP.
func (s *Service) Stale(minors []string) ([]string, error) {
	builds, err := s.folders(minors)
	if err != nil {
		return nil, err
	}

	var stale []string

	for _, b := range builds {
		late, err := s.isStale(b)
		if err != nil {
			return nil, err
		}

		if late {
			stale = append(stale, b.minor)
		}
	}

	return stale, nil
}

// StaleNotices returns a NoticeIniStale for each version that Stale returns,
// for the document of a command that reads, and an empty list, not nil, when
// there is none.
func (s *Service) StaleNotices(minors []string) ([]Notice, error) {
	stale, err := s.Stale(minors)

	notices := make([]Notice, 0, len(stale))
	for _, minor := range stale {
		notices = append(notices, Notice{Code: NoticeIniStale, Version: minor})
	}

	return notices, err
}

// noteStale adds to w, the Writing of a sync that only says what it would
// do, a NoticeIniStale for each of targets whose php.ini is late.
func (s *Service) noteStale(w Writing, targets []build) (Writing, error) {
	minors := make([]string, 0, len(targets))
	for _, b := range targets {
		minors = append(minors, b.minor)
	}

	notices, err := s.StaleNotices(minors)
	w.Notices = append(w.Notices, notices...)

	return w, err
}

// WarnStale prints one warning for the versions that the NoticeIniStale of
// notices name, and the command that brings their php.ini up to date. Without
// one it prints nothing.
func WarnStale(out *console.Console, notices []Notice) error {
	var minors console.Names

	for _, notice := range notices {
		if notice.Code == NoticeIniStale {
			minors = append(minors, notice.Version)
		}
	}

	if len(minors) == 0 {
		return nil
	}

	if err := out.Warning("phpini.notice_php_ini_stale", minors); err != nil {
		return err
	}

	return out.Next("phpini.notice_php_ini_stale_next")
}

// Unwritten returns the extensions that the settings turn on for minor and
// that its php.ini, late (see Stale), does not load yet, and none when it is
// not late.
func (s *Service) Unwritten(minor string) (map[string]bool, error) {
	builds, err := s.folders([]string{minor})
	if err != nil {
		return nil, err
	}

	late, err := s.isStale(builds[0])
	if err != nil || !late {
		return nil, err
	}

	given, err := s.settingsBlock(builds[0])
	if err != nil {
		return nil, err
	}

	text, _, err := builds[0].currentIni()
	asked := readIni(text).extensions

	maps.DeleteFunc(given.extensions, func(name string, _ bool) bool { return asked[name] })

	return given.extensions, err
}

// isStale reports whether the php.ini of b is behind the settings, as Stale
// says.
func (s *Service) isStale(b build) (bool, error) {
	text, found, err := b.currentIni()
	if err != nil || !found {
		return err == nil, err
	}

	if Edited(text) {
		return false, nil
	}

	given, err := s.settingsBlock(b)
	if err != nil {
		return false, err
	}

	written := readIni(phpvBlock(text))

	return !maps.Equal(written.directives, given.directives) || !maps.Equal(written.extensions, given.extensions), nil
}

// settingsBlock returns what the block of phpv says in the php.ini that the
// layers render for b now. An extension that the version layer turns on and b
// lacks is left out, as no php.ini can hold it.
func (s *Service) settingsBlock(b build) (iniFile, error) {
	global, version, err := s.readLayers(b.minor)
	if err != nil {
		return iniFile{}, err
	}

	dlls, err := readDLLs(b.extDir())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return iniFile{}, err
	}

	maps.DeleteFunc(version.Extensions, func(name string, on bool) bool {
		_, has := dlls[name]

		return on && !has
	})

	merged, err := merge(b.minor, global, version, dlls)
	if err != nil {
		return iniFile{}, err
	}

	return readIni(phpvBlock(render(nil, merged))), nil
}

// phpvBlock returns the block that phpv added to text, a php.ini that it
// wrote: from the last blockMarker on.
func phpvBlock(text []byte) []byte {
	return text[max(bytes.LastIndex(text, []byte(blockMarker)), 0):]
}
