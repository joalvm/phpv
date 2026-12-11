package platform

import "unicode/utf8"

// FromANSI returns text, which a Windows program printed, as UTF-8. A
// program that is not built for UTF-8 prints in the ANSI code page of the
// machine, so a path with a letter like ñ comes as a byte that is no UTF-8.
// Text that is valid UTF-8, ASCII included, comes back as it is. Outside
// Windows, every text does.
func FromANSI(text string) string {
	if utf8.ValidString(text) {
		return text
	}

	return decodeANSI(text)
}
