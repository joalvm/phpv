package phpbuild

import (
	"context"
	"fmt"
)

// DownloadsURL is the base URL of the PHP builds for Windows: the folder
// of downloads.php.net that holds releases/.
const DownloadsURL = "https://downloads.php.net/~windows/"

// texter gets the body of a URL as text, as *download.Client does.
type texter interface {
	Text(ctx context.Context, url string) (string, error)
}

// Fetch reads the index of the builds under baseURL, like DownloadsURL:
// the releases/ and releases/archives/ listings and
// releases/sha256sum.txt. It stops at the first of them it cannot read.
func Fetch(ctx context.Context, client texter, baseURL string) (Index, error) {
	base, err := parseBase(baseURL)
	if err != nil {
		return Index{}, err
	}

	releases, err := client.Text(ctx, base.JoinPath("releases/").String())
	if err != nil {
		return Index{}, fmt.Errorf("fetch the PHP builds: %w", err)
	}

	archives, err := client.Text(ctx, base.JoinPath("releases", "archives/").String())
	if err != nil {
		return Index{}, fmt.Errorf("fetch the PHP builds: %w", err)
	}

	sums, err := client.Text(ctx, base.JoinPath("releases", "sha256sum.txt").String())
	if err != nil {
		return Index{}, fmt.Errorf("fetch the PHP builds: %w", err)
	}

	return parse(releases, archives, sums, base)
}
