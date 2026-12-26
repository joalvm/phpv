package composer

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
)

// packagist returns a Service whose packagist.org answers every request with
// status and body, and the requests that it got.
func packagist(t *testing.T, status int, body string) (*Service, <-chan *http.Request) {
	t.Helper()

	requests := make(chan *http.Request, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Clone(context.Background())

		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)

	client := download.New(download.Options{Backoff: time.Millisecond, UserAgent: "phpv/v9.9.9 (+test)"})

	return New(newHome(t), client, "").WithPackagist(server.URL + "/"), requests
}

func TestSearchPackages_AsksForWhatWasTyped(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", 300)

	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "a_word", text: "  laravel \t", want: "laravel"},
		{name: "signs_of_an_address", text: "a b&c#d?e=f", want: "a b&c#d?e=f"},
		{name: "accents", text: "búsqueda", want: "búsqueda"},
		{name: "a_long_text", text: long, want: long},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, requests := packagist(t, http.StatusOK, `{"results": []}`)

			found, err := s.SearchPackages(t.Context(), tc.text)
			if err != nil || len(found) != 0 {
				t.Fatalf("SearchPackages(%q) = %v, %v, want nothing", tc.text, found, err)
			}

			r := <-requests
			query := r.URL.Query()

			if r.URL.Path != "/search.json" || query.Get("q") != tc.want || query.Get("per_page") != "15" || len(query) != 2 {
				t.Errorf("SearchPackages(%q) asked %s, want /search.json with q=%q and per_page=15", tc.text, r.URL, tc.want)
			}

			if got, want := r.UserAgent(), "phpv/v9.9.9 (+test)"; got != want {
				t.Errorf("SearchPackages(%q) sent User-Agent %q, want %q", tc.text, got, want)
			}
		})
	}
}

func TestSearchPackages_AsksNothingOfAnEmptyText(t *testing.T) {
	t.Parallel()

	s, requests := packagist(t, http.StatusOK, `{"results": []}`)

	for _, text := range []string{"", " \t\n"} {
		if found, err := s.SearchPackages(t.Context(), text); found != nil || err != nil {
			t.Errorf("SearchPackages(%q) = %v, %v, want nothing", text, found, err)
		}
	}

	if len(requests) != 0 {
		t.Errorf("an empty search made %d requests, want none", len(requests))
	}
}

func TestSearchPackages_ReturnsWhatCanBeRequiredInTheOrderOfPackagist(t *testing.T) {
	t.Parallel()

	s, _ := packagist(t, http.StatusOK, `{"total": 5, "results": [
		{"name": "z/last", "description": "Análisis\r\n\tde  código \u001b[31mrojo\u001b]0;x\u0007 ", "downloads": 12},
		{"name": "psr/log-implementation", "virtual": true},
		{"name": "--version", "description": "no package"},
		{"name": "a/bare"}
	]}`)

	found, err := s.SearchPackages(t.Context(), "a")
	if err != nil {
		t.Fatalf("SearchPackages error = %v", err)
	}

	want := []FoundPackage{
		{Name: "z/last", Description: "Análisis de código [31mrojo]0;x", Downloads: 12},
		{Name: "a/bare"},
	}
	if diff := cmp.Diff(want, found); diff != "" {
		t.Errorf("SearchPackages (-want +got):\n%s", diff)
	}
}

func TestSearchPackages_SaysWhyASearchFailed(t *testing.T) {
	t.Parallel()

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	const noList = "its answer is no list of results"

	tests := []struct {
		name   string
		status int
		body   string
		closed bool
		want   string
	}{
		{name: "a_page", status: http.StatusOK, body: "<!DOCTYPE html><title>Down</title>", want: noList},
		{name: "another_document", status: http.StatusOK, body: `{"status": "error"}`, want: noList},
		{name: "not_found", status: http.StatusNotFound, want: "it answered with status 404"},
		{name: "a_server_error", status: http.StatusInternalServerError, want: "it answered with status 500"},
		{name: "no_network", closed: true, want: "dial tcp"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, _ := packagist(t, tc.status, tc.body)
			if tc.closed {
				s = s.WithPackagist(gone.URL)
			}

			found, err := s.SearchPackages(t.Context(), "secret words")

			translator, err2 := i18n.New(i18n.English)
			if err2 != nil {
				t.Fatal(err2)
			}

			out := console.New(console.Options{Stdout: io.Discard, Stderr: io.Discard, Stdin: strings.NewReader(""), Translator: translator})
			failure := out.Diagnose(err, ErrorTable())

			if found != nil || failure.Code != "packages_search_failed" || failure.Hint == "" ||
				!strings.HasPrefix(failure.Message, "Could not search for packages on packagist.org: "+tc.want) {
				t.Errorf("SearchPackages = %v, %s %q, %q, want packages_search_failed with %q", found, failure.Code, failure.Message, failure.Hint, tc.want)
			}

			if strings.Contains(failure.Message, "secret") {
				t.Errorf("message %q holds what was typed", failure.Message)
			}
		})
	}
}

func TestSearchPackages_StopsWithItsContext(t *testing.T) {
	t.Parallel()

	s, _ := packagist(t, http.StatusOK, `{"results": []}`)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := s.SearchPackages(ctx, "a"); !errors.Is(err, context.Canceled) {
		t.Errorf("SearchPackages of a canceled search error = %v, want context.Canceled", err)
	}
}

func TestWithPackagist_TakesPackagistWhenNoURLIsGiven(t *testing.T) {
	t.Parallel()

	s := newService(newHome(t), "")

	for _, got := range []string{s.packagist, s.WithPackagist("").packagist} {
		if got != "https://packagist.org" {
			t.Errorf("the packagist.org of a Service = %q, want https://packagist.org", got)
		}
	}
}

func FuzzReadSearch(f *testing.F) {
	f.Add(`{"results": [{"name": "a/b", "description": "x\u001b[2J\ny", "downloads": 1}]}`)
	f.Add(`{"results": [null, {"name": 1}, {"virtual": "yes"}]}`)
	f.Add(`{"results": null}`)
	f.Add(`<html>`)

	f.Fuzz(func(t *testing.T, body string) {
		found, _ := readSearch(body)

		for _, one := range found {
			if !packageName.MatchString(one.Name) || strings.ContainsFunc(one.Description, func(r rune) bool { return !unicode.IsPrint(r) }) {
				t.Errorf("readSearch(%q) holds %+v, want a package with a printable line", body, one)
			}
		}
	})
}
