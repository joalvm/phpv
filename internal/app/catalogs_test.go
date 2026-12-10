package app

import (
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
)

func TestCatalogs_EveryPairMatches(t *testing.T) {
	t.Parallel()

	pairs := catalogs()
	if len(pairs) == 0 {
		t.Fatal("catalogs() = no pairs, want the pairs of app and console")
	}

	for _, pair := range pairs {
		if mismatches := i18n.Compare(pair); len(mismatches) != 0 {
			t.Errorf("i18n.Compare(pair) = %+v, want none", mismatches)
		}
	}

	if _, err := i18n.NewTranslator(i18n.English, pairs...); err != nil {
		t.Errorf("NewTranslator(catalogs()) error = %v, want every key in one pair", err)
	}
}
