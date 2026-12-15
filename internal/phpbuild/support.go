package phpbuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// errNoBranches is the error of FetchSupport for sources that give no
// address of the support document.
var errNoBranches = errors.New("the address is empty")

// FetchSupport reads src.Branches, the support document of the PHP
// project, and returns the state of each minor version it names, by the
// name of the version, like 8.5. A version that the document does not name
// is absent from the map, and a caller reads that as unknown. It asks one
// address only: the document has no mirror.
//
// The document is a JSON array of objects. The state of an object is
// stable, security or eol; any other state, or none, gives SupportUnknown.
// An object whose branch is not the name of a minor version is left out,
// and so is a value of the array that is no object.
func FetchSupport(ctx context.Context, client texter, src Sources) (map[string]Support, error) {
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

	support := make(map[string]Support, len(entries))

	for _, entry := range entries {
		object, ok := entry.(map[string]any)
		if !ok {
			continue
		}

		if name, ok := object["branch"].(string); ok && minorPattern.MatchString(name) {
			support[name] = supportOf(object["state"])
		}
	}

	return support, nil
}

// supportError says that the support document at address could not be read.
func supportError(address string, err error) error {
	return fmt.Errorf("read the support of each PHP version from %q: %w", address, err)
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
