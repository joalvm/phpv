package app_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRun_EveryRequestNamesPhpvAndItsVersion(t *testing.T) {
	t.Parallel()

	agents := make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agents <- r.UserAgent()

		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	m := newMachine(t, nil)
	m.composerURL = server.URL
	m.phpvVersion = "v9.9.9"

	m.run("install", "composer")

	select {
	case got := <-agents:
		if want := "phpv/v9.9.9 (+https://github.com/joalvm/phpv)"; got != want {
			t.Errorf("phpv install composer sent User-Agent %q, want %q", got, want)
		}
	default:
		t.Error("phpv install composer made no request")
	}
}
