package screen

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/versions"
)

// supportCell returns how far PHP supports a version and until when, a warning
// when it is only the security. Without the day it says only the kind, and
// nothing when PHP does not say.
func (m Model) supportCell(period phpbuild.SupportPeriod) console.Cell {
	switch period.State {
	case phpbuild.SupportSupported:
		text := m.dated(period.Until, "screen.versions_support_full", "screen.versions_support_full_undated")

		return console.Cell{Text: text}
	case phpbuild.SupportSecurity:
		text := m.dated(period.Until, "screen.versions_support_security", "screen.versions_support_security_undated")

		return console.Cell{Text: text, Tone: console.ToneWarning}
	case phpbuild.SupportEOL:
		return console.Cell{Text: m.text("screen.versions_support_none"), Tone: console.ToneFaint}
	case phpbuild.SupportUnknown:
	}

	return console.Cell{}
}

// dated returns the text of key with day, or the one of undated without one.
func (m Model) dated(day, key, undated string) string {
	if day == "" {
		return m.text(undated)
	}

	return m.text(key, day)
}

// versionText returns the text under the list on the row of v: that a damaged
// one lacks php.exe, or until when PHP gives it full support and security
// fixes, or when they ended. Without a day that the text needs, there is none.
func (m Model) versionText(v versions.Version) string {
	if v.Damaged {
		return m.text("screen.versions_line_damaged", v.Minor)
	}

	full, security := v.Support.Until, v.Support.SecurityUntil
	if security == "" {
		return ""
	}

	switch v.Support.State {
	case phpbuild.SupportSupported:
		if full == "" {
			return ""
		}

		return m.text("screen.versions_line_full", v.Minor, full, security)
	case phpbuild.SupportSecurity:
		return m.text("screen.versions_line_security", v.Minor, security)
	case phpbuild.SupportEOL:
		return m.text("screen.versions_line_none", v.Minor, security)
	case phpbuild.SupportUnknown:
	}

	return ""
}
