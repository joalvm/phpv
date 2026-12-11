package composer

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
)

// newHome returns a phpv folder whose path has a space and letters beyond
// ASCII, so every path the use cases build is tested with them. It waits
// 20 milliseconds for a lock, not seconds.
func newHome(t *testing.T) home.Home {
	t.Helper()

	return home.New(filepath.Join(t.TempDir(), "phpv ñandú"), home.Options{LockWait: 20 * time.Millisecond})
}

// newService returns the Service of h whose downloads wait milliseconds
// between attempts, and whose getcomposer.org is the server at baseURL.
func newService(h home.Home, baseURL string) *Service {
	return New(h, download.New(download.Options{Backoff: time.Millisecond}), baseURL)
}

func TestNew_TakesTheOfficialSiteWhenNoURLIsGiven(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		base string
		want string
	}{
		{name: "empty", base: "", want: "https://getcomposer.org"},
		{name: "given", base: "http://127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{name: "final_slash_dropped", base: "http://127.0.0.1:8080/", want: "http://127.0.0.1:8080"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := newService(newHome(t), tc.base).baseURL; got != tc.want {
				t.Errorf("New(%q).baseURL = %q, want %q", tc.base, got, tc.want)
			}
		})
	}
}
