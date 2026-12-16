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

func TestProgressText_GivesTheMegabytesTheSizeAndThePercentage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		progress download.Progress
		english  string
		spanish  string
	}{
		{name: "nothing_of_a_known_size", progress: download.Progress{Total: wholeFile}, english: "0.0 of 35.0 MB (0%)", spanish: "0.0 de 35.0 MB (0%)"},
		{name: "a_part", progress: download.Progress{Received: someOfIt, Total: wholeFile}, english: "12.4 of 35.0 MB (35%)", spanish: "12.4 de 35.0 MB (35%)"},
		{name: "one_byte_short", progress: download.Progress{Received: wholeFile - 1, Total: wholeFile}, english: "35.0 of 35.0 MB (99%)", spanish: "35.0 de 35.0 MB (99%)"},
		{name: "the_whole", progress: download.Progress{Received: wholeFile, Total: wholeFile}, english: "35.0 of 35.0 MB (100%)", spanish: "35.0 de 35.0 MB (100%)"},
		{name: "more_than_the_size", progress: download.Progress{Received: wholeFile + 1, Total: wholeFile}, english: "35.0 of 35.0 MB (100%)", spanish: "35.0 de 35.0 MB (100%)"},
		{name: "a_size_that_is_unknown", progress: download.Progress{Received: someOfIt, Total: -1}, english: "12.4 MB", spanish: "12.4 MB"},
		{name: "a_size_of_zero", progress: download.Progress{Received: someOfIt}, english: "12.4 MB", spanish: "12.4 MB"},
		{name: "nothing_of_an_unknown_size", progress: download.Progress{Total: -1}, english: "0.0 MB", spanish: "0.0 MB"},
	}

	for _, tc := range tests {
		for lang, want := range map[i18n.Lang]string{i18n.English: tc.english, "es": tc.spanish} {
			t.Run(tc.name+"_"+string(lang), func(t *testing.T) {
				t.Parallel()

				translator, err := i18n.New(lang)
				if err != nil {
					t.Fatalf("i18n.New(%s) error = %v", lang, err)
				}

				if got := progressText(translator, tc.progress); got != want {
					t.Errorf("progressText(%s, %+v) = %q, want %q", lang, tc.progress, got, want)
				}
			})
		}
	}
}

func TestProgressReporter_ShowsACountAndErasesTheLineWhenTheFileEnds(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{Stdout: &stdout, Stderr: &stderr, Translator: translator, StderrIsTerminal: true})
	report := progressReporter(translator, out)

	report(download.Progress{Received: someOfIt, Total: wholeFile})
	report(download.Progress{Received: wholeFile, Total: wholeFile, Done: true})

	want := "\r12.4 of 35.0 MB (35%)" + "\r" + strings.Repeat(" ", 21) + "\r"
	if stderr.String() != want || stdout.Len() != 0 {
		t.Errorf("a count and the end of a file wrote stderr %q, stdout %q, want stderr %q and no stdout", stderr.String(), stdout.String(), want)
	}
}
