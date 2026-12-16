package main

import "testing"

func TestToANSI(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "ascii_stays", text: `C:\phpv\php.ini`, want: `C:\phpv\php.ini`},
		{name: "a_latin1_letter_is_one_byte", text: "phpv ñandú", want: "phpv \xf1and\xfa"},
		{name: "the_last_latin1_letter", text: "ÿ", want: "\xff"},
		{name: "a_letter_beyond_latin1_comes_as_a_question_mark", text: "a€b", want: "a?b"},
		{name: "empty", text: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := toANSI(tc.text); got != tc.want {
				t.Errorf("toANSI(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}
