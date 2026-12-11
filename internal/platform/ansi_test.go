package platform

import "testing"

func TestFromANSI_KeepsTextThatIsValidUTF8(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
	}{
		{name: "nothing", text: ""},
		{name: "ascii", text: `C:\Users\ana\php.ini`},
		{name: "letters_with_accents_in_utf8", text: `C:\phpv ñandú\php.ini`},
		{name: "letters_outside_latin_in_utf8", text: "C:\\Users\\日本語\\php.ini"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := FromANSI(tc.text); got != tc.text {
				t.Errorf("FromANSI(%q) = %q, want the text as it is", tc.text, got)
			}
		})
	}
}
