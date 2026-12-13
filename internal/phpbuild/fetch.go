package phpbuild

import (
	"context"
	"fmt"
	"net/url"
)

// DownloadsURL is the base URL of the PHP builds for Windows: the folder
// of downloads.php.net that holds releases/.
const DownloadsURL = "https://downloads.php.net/~windows/"

// texter gets the body of a URL as text, as *download.Client does.
type texter interface {
	Text(ctx context.Context, url string) (string, error)
}

// Fetch reads the index of the builds under src.Downloads: the releases/
// and releases/archives/ listings and releases/sha256sum.txt. When one of
// them cannot be read, it reads src.ReleasesJSON instead, when there is
// one, as The release index, step 7, says. A sha256sum.txt that is read
// and cannot be parsed stops the index without that fallback: a change
// of format never turns the check off.
func Fetch(ctx context.Context, client texter, src Sources) (Index, error) {
	base, err := parseBase(src.Downloads)
	if err != nil {
		return Index{}, err
	}

	texts, err := readListings(ctx, client, base)
	if err == nil {
		return parse(texts[0], texts[1], texts[2], base)
	}

	if src.ReleasesJSON == "" {
		return Index{}, err
	}

	text, jsonErr := client.Text(ctx, src.ReleasesJSON)
	if jsonErr != nil {
		return Index{}, fmt.Errorf("%w; read the index from %s: %w", err, src.ReleasesJSON, jsonErr)
	}

	return parseReleasesJSON(text, base)
}

// readListings reads the releases/ listing, the releases/archives/
// listing and sha256sum.txt under base, in that order, and stops at the
// first it cannot read.
func readListings(ctx context.Context, client texter, base *url.URL) ([]string, error) {
	paths := []string{
		base.JoinPath("releases/").String(),
		base.JoinPath("releases", "archives/").String(),
		base.JoinPath("releases", "sha256sum.txt").String(),
	}

	texts := make([]string, len(paths))

	for i, path := range paths {
		text, err := client.Text(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("fetch the PHP builds: %w", err)
		}

		texts[i] = text
	}

	return texts, nil
}
