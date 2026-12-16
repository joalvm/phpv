package console

import "testing"

func TestNames_JoinsTheLastOneWithTheWordOfTheLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		names Names
		want  string
	}{
		{name: "none", texts: english(), want: ""},
		{name: "one", texts: spanish(), names: Names{"intl"}, want: "intl"},
		{name: "two", texts: english(), names: Names{"gd", "intl"}, want: "gd and intl"},
		{name: "three", texts: english(), names: Names{"8.3", "8.4", "8.5"}, want: "8.3, 8.4 and 8.5"},
		{name: "spanish", texts: spanish(), names: Names{"gd", "intl", "redis"}, want: "gd, intl y redis"},
		{name: "spanish_before_i", texts: spanish(), names: Names{"gd", "intl"}, want: "gd e intl"},
		{name: "spanish_before_hi", texts: spanish(), names: Names{"acme/a", "hi-folks/b"}, want: "acme/a e hi-folks/b"},
		{name: "spanish_before_hie", texts: spanish(), names: Names{"acme/a", "hierro/b"}, want: "acme/a y hierro/b"},
		{name: "spanish_before_an_empty_name", texts: spanish(), names: Names{"gd", ""}, want: "gd y "},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.names.In(tc.texts); got != tc.want {
				t.Errorf("Names%q.In() = %q, want %q", []string(tc.names), got, tc.want)
			}
		})
	}
}
