package platform

import (
	"testing"

	"golang.org/x/sys/windows"
)

// codePageWesternEurope is the ANSI code page of Windows in Western Europe
// and the Americas, the one whose bytes the test below writes.
const codePageWesternEurope = 1252

func TestFromANSI_ConvertsTheBytesOfTheANSICodePageToUTF8(t *testing.T) {
	t.Parallel()

	if windows.GetACP() != codePageWesternEurope {
		t.Skipf("the ANSI code page of this machine is %d, and this test writes bytes of %d", windows.GetACP(), codePageWesternEurope)
	}

	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "a_letter_with_a_tilde", text: "C:\\phpv \xf1andu\\php.ini", want: `C:\phpv ñandu\php.ini`},
		{name: "two_letters_with_accents", text: "C:\\phpv \xf1and\xfa\\php.ini", want: `C:\phpv ñandú\php.ini`},
		{name: "the_euro_sign_that_latin1_lacks", text: "\x80 5", want: "€ 5"},
		{name: "a_line_end_kept", text: "Jos\xe9\r\n", want: "José\r\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := FromANSI(tc.text); got != tc.want {
				t.Errorf("FromANSI(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}
