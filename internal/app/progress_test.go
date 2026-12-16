package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
)

// A file of 35 megabytes, and 12.4 of them, as bytes.
const (
	wholeFile = 35 * 1024 * 1024
	someOfIt  = 13002342
)

func TestProgressReporter_HandsTheCountToTheConsoleAndErasesTheLineWhenTheFileEnds(t *testing.T) {
	t.Parallel()

	// 35 percent of 52 cells is 18 full cells, and the line is 77 columns wide.
	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{name: "english", lang: i18n.English, want: "\r  " + strings.Repeat("█", 18) + strings.Repeat("░", 34) + "  35 %  12.4 of 35.0 MB"},
		{name: "spanish", lang: "es", want: "\r  " + strings.Repeat("█", 18) + strings.Repeat("░", 34) + "  35 %  12,4 de 35,0 MB"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			translator, err := i18n.New(tc.lang)
			if err != nil {
				t.Fatalf("i18n.New(%s) error = %v", tc.lang, err)
			}

			var stdout, stderr bytes.Buffer

			out := console.New(console.Options{Stdout: &stdout, Stderr: &stderr, Translator: translator, StderrIsTerminal: true})
			report := progressReporter(out)

			report(download.Progress{Received: someOfIt, Total: wholeFile})
			report(download.Progress{Received: wholeFile, Total: wholeFile, Done: true})

			want := tc.want + "\r" + strings.Repeat(" ", 77) + "\r"
			if stderr.String() != want || stdout.Len() != 0 {
				t.Errorf("a count and the end of a file wrote stderr %q, stdout %q, want stderr %q and no stdout", stderr.String(), stdout.String(), want)
			}
		})
	}
}

func TestProgressReporter_ShowsOnlyTheMegabytesOfAFileOfUnknownSize(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	var stderr bytes.Buffer

	out := console.New(console.Options{Stdout: &bytes.Buffer{}, Stderr: &stderr, Translator: translator, StderrIsTerminal: true})

	progressReporter(out)(download.Progress{Received: someOfIt, Total: -1})

	if want := "\r  12.4 MB"; stderr.String() != want {
		t.Errorf("a count of a file with no size wrote stderr %q, want %q", stderr.String(), want)
	}
}
