package project

import (
	"slices"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
)

func TestListed_PutsWhatTurnsOnBeforeWhatDoesNotAndWhatDoes(t *testing.T) {
	t.Parallel()

	texts, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	asked := func(name string, state State) Extension {
		return Extension{Name: name, State: state, RequiredBy: []string{"composer.json", "acme/a", "acme/b"}}
	}

	got := Listed(texts, Report{
		PHP: PHP{Minor: "8.5"},
		Extensions: []Extension{
			asked("ctype", BuiltIn), asked("curl", Active), asked("gd", Pending), asked("redis", Missing),
			asked("bz2", Pending), asked("ffi", OffInVersion),
		},
	})

	names := make([]string, len(got))
	for i, one := range got {
		names[i] = one.Name
	}

	if want := []string{"bz2", "gd", "ffi", "redis", "curl", "ctype"}; !slices.Equal(names, want) {
		t.Fatalf("Listed() = %v, want %v", names, want)
	}

	if want := "composer.json, +2"; got[0].AskedBy != want {
		t.Errorf("AskedBy = %q, want %q", got[0].AskedBy, want)
	}

	redis := got[3]
	if redis.Refusal.Key != "project.needs_pecl" || redis.Word.Text == "" {
		t.Errorf("Listed() of a missing extension = %+v, want a word and why no setting gives it", redis)
	}

	if got[0].Word.Text != "" || got[0].Refusal.Key != "" {
		t.Errorf("Listed() of a pending extension = %+v, want no word and no refusal", got[0])
	}
}
