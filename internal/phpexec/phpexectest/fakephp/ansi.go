package main

import "strings"

// toANSI returns text as PHP on a Western Windows prints a file path: in the
// ANSI code page Windows-1252, where each letter of Latin-1 is the one byte
// of its code, so ñ is 0xF1 and no UTF-8. A letter beyond Latin-1 comes as ?,
// as Windows converts a letter its code page lacks. The fake imports only the
// standard library and builds on any system, so it does not ask Windows for
// the code page of the machine.
func toANSI(text string) string {
	var out strings.Builder

	for _, r := range text {
		if r > 0xFF {
			r = '?'
		}

		out.WriteByte(byte(r))
	}

	return out.String()
}
