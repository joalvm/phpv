package platform

import (
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// codePageACP is the code page that MultiByteToWideChar reads as the ANSI
// code page of the machine.
const codePageACP = 0

// decodeANSI converts text from the ANSI code page of the machine. A text
// that Windows cannot convert comes back with U+FFFD in place of each byte
// that is no UTF-8.
func decodeANSI(text string) string {
	raw := []byte(text)

	size, err := windows.MultiByteToWideChar(codePageACP, 0, &raw[0], int32(len(raw)), nil, 0)
	if err != nil || size == 0 {
		return strings.ToValidUTF8(text, "\uFFFD")
	}

	wide := make([]uint16, size)

	if _, err := windows.MultiByteToWideChar(codePageACP, 0, &raw[0], int32(len(raw)), &wide[0], size); err != nil {
		return strings.ToValidUTF8(text, "\uFFFD")
	}

	return string(utf16.Decode(wide))
}
