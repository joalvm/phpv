package i18n

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestCompare_ReportsKeysAndArgumentsThatDiffer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		pair Pair
		want []Mismatch
	}{
		{
			name: "same_keys_and_verbs",
			pair: Pair{
				EN: Catalog{"app.a": "hello %s", "app.b": "plain"},
				ES: Catalog{"app.a": "hola %s", "app.b": "simple"},
			},
		},
		{
			name: "a_key_missing_on_each_side",
			pair: Pair{
				EN: Catalog{"app.only_en": "x", "app.both": "x"},
				ES: Catalog{"app.only_es": "x", "app.both": "x"},
			},
			want: []Mismatch{
				{Key: "app.only_en", Problem: MissingInSpanish},
				{Key: "app.only_es", Problem: MissingInEnglish},
			},
		},
		{
			name: "string_against_integer",
			pair: Pair{
				EN: Catalog{"app.a": "%s versions"},
				ES: Catalog{"app.a": "%d versiones"},
			},
			want: []Mismatch{{Key: "app.a", Problem: ArgumentsDiffer}},
		},
		{
			name: "percent_sign_is_not_an_argument",
			pair: Pair{
				EN: Catalog{"app.a": "100%% of %s"},
				ES: Catalog{"app.a": "el 100%% de %s"},
			},
		},
		{
			name: "percent_sign_against_a_verb",
			pair: Pair{
				EN: Catalog{"app.a": "100%%"},
				ES: Catalog{"app.a": "100%d"},
			},
			want: []Mismatch{{Key: "app.a", Problem: ArgumentsDiffer}},
		},
		{
			name: "explicit_indexes_keep_each_verb",
			pair: Pair{
				EN: Catalog{"app.a": "%d of %s"},
				ES: Catalog{"app.a": "%[2]s: %[1]d"},
			},
		},
		{
			name: "same_verbs_on_different_arguments",
			pair: Pair{
				EN: Catalog{"app.a": "%s then %d"},
				ES: Catalog{"app.a": "%d y luego %s"},
			},
			want: []Mismatch{{Key: "app.a", Problem: ArgumentsDiffer}},
		},
		{
			name: "one_argument_more",
			pair: Pair{
				EN: Catalog{"app.a": "%s"},
				ES: Catalog{"app.a": "%s %s"},
			},
			want: []Mismatch{{Key: "app.a", Problem: ArgumentsDiffer}},
		},
		{
			name: "flags_and_width_keep_the_verb",
			pair: Pair{
				EN: Catalog{"app.a": "%-10s %5.2f"},
				ES: Catalog{"app.a": "%s %f"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Compare(tc.pair)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Compare(%v) (-want +got):\n%s", tc.pair, diff)
			}
		})
	}
}
