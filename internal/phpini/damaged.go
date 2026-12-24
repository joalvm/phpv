package phpini

import (
	"errors"

	"github.com/joalvm/phpv/internal/console"
)

// noteDamaged adds to w, the Writing of a command that ended with err, a
// NoticeVersionDamaged for each damaged version, whether anything changed or
// not, since each takes the settings once it is repaired. Only a Writing of
// the global layer reaches them: the one of a version is refused when that
// version is damaged. An err that stopped the command comes back as it is; a
// failed rename leaves a Writing worth the notices.
func (s *Service) noteDamaged(w Writing, err error) (Writing, error) {
	if (err != nil && !renamed(err)) || w.Layer != globalLayerName {
		return w, err
	}

	damaged, listErr := s.home.Damaged()
	if listErr != nil {
		return w, errors.Join(err, listErr)
	}

	for _, version := range damaged {
		w.Notices = append(w.Notices, Notice{Code: NoticeVersionDamaged, Version: version.Minor})
	}

	return w, err
}

// WarnDamaged prints the warning of a NoticeVersionDamaged of the version
// minor, and the command that repairs it.
func WarnDamaged(out *console.Console, minor string) error {
	if err := out.Warning("phpini.notice_version_damaged", minor); err != nil {
		return err
	}

	return out.Next("phpini.notice_version_damaged_next", minor, minor)
}
