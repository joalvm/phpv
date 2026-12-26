package phpbuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Support says how far the PHP project supports a minor version.
type Support string

const (
	// SupportSupported is a version that still gets fixes of every kind.
	SupportSupported Support = "supported"

	// SupportSecurity is a version that gets security fixes only.
	SupportSecurity Support = "security"

	// SupportEOL is a version whose support ended.
	SupportEOL Support = "eol"

	// SupportUnknown is a version whose state the PHP project gave in
	// words that phpv does not know, or did not give.
	SupportUnknown Support = "unknown"
)

// SupportPeriod is how far the PHP project supports a minor version, and
// until when.
type SupportPeriod struct {
	State Support

	// Until is the day that State ends, as YYYY-MM-DD: the end of the active
	// support of a supported version, and of the security fixes of one that
	// gets those alone. It is empty for any other state, and when the
	// document gives no day that phpv can read.
	Until string

	// SecurityUntil is the day that the security fixes end, or ended, as
	// YYYY-MM-DD, whatever the State. It is empty when the document gives no
	// day that phpv can read.
	SecurityUntil string
}

// errNoBranches is the error of FetchSupport for sources that give no
// address of the support document.
var errNoBranches = errors.New("the address is empty")

// FetchSupport reads src.Branches, the support document of the PHP
// project, and returns the support of each minor version it names, by the
// name of the version, like 8.5. A version that the document does not name
// is absent from the map, and a caller reads that as unknown. It asks one
// address only: the document has no mirror.
//
// The document is a JSON array of objects. The state of an object is
// stable, security or eol; any other state, or none, gives SupportUnknown.
// An object whose branch is not the name of a minor version is left out,
// and so is a value of the array that is no object. The days that a state
// ends are active_support_end and security_support_end, in RFC 3339.
func FetchSupport(ctx context.Context, client texter, src Sources) (map[string]SupportPeriod, error) {
	if src.Branches == "" {
		return nil, supportError(src.Branches, errNoBranches)
	}

	text, err := client.Text(ctx, src.Branches)
	if err != nil {
		return nil, supportError(src.Branches, err)
	}

	var entries []any
	if err := json.Unmarshal([]byte(text), &entries); err != nil {
		return nil, supportError(src.Branches, err)
	}

	// A null is valid JSON, and gives no array.
	if entries == nil {
		return nil, supportError(src.Branches, errors.New("the document is no JSON array"))
	}

	support := make(map[string]SupportPeriod, len(entries))

	for _, entry := range entries {
		object, ok := entry.(map[string]any)
		if !ok {
			continue
		}

		if name, ok := object["branch"].(string); ok && minorPattern.MatchString(name) {
			support[name] = periodOf(object)
		}
	}

	return support, nil
}

// supportError says that the support document at address could not be read.
func supportError(address string, err error) error {
	return fmt.Errorf("read the support of each PHP version from %q: %w", address, err)
}

// periodOf returns the support that an entry of the document gives, with the
// day that it ends.
func periodOf(entry map[string]any) SupportPeriod {
	period := SupportPeriod{State: supportOf(entry["state"]), SecurityUntil: dayOf(entry["security_support_end"])}

	switch period.State {
	case SupportSupported:
		period.Until = dayOf(entry["active_support_end"])
	case SupportSecurity:
		period.Until = period.SecurityUntil
	case SupportEOL, SupportUnknown:
	}

	return period
}

// dayOf returns the day written in the date of an entry, in the zone that it
// is written with, or "" for a value that is no date of RFC 3339.
func dayOf(value any) string {
	text, ok := value.(string)
	if !ok {
		return ""
	}

	date, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return ""
	}

	return date.Format(time.DateOnly)
}

// supportOf returns the support that the state of an entry of the
// document names.
func supportOf(state any) Support {
	switch state {
	case "stable":
		return SupportSupported
	case "security":
		return SupportSecurity
	case "eol":
		return SupportEOL
	default:
		return SupportUnknown
	}
}
