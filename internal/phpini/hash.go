package phpini

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
)

// hashPrefix starts the line of a generated php.ini that holds its hash.
const hashPrefix = "; phpv-hash: "

// textHash returns the SHA-256 of text in hex: the hash that a generated
// php.ini holds of itself without its phpv-hash line.
func textHash(text []byte) string {
	sum := sha256.Sum256(text)

	return hex.EncodeToString(sum[:])
}

// Edited reports whether text, the content of a php.ini, changed since
// phpv generated it: it has no phpv-hash line, like the php.ini of the
// PowerShell phpv, or the rest of it no longer has the hash on that line.
func Edited(text []byte) bool {
	rest, sum, ok := cutHashLine(text)

	return !ok || sum != textHash(rest)
}

// cutHashLine returns text without its phpv-hash line, the hash on that
// line, and whether text has one. The block comes after the base, so the
// line that counts is the last one.
func cutHashLine(text []byte) ([]byte, string, bool) {
	start, end := -1, -1
	offset := 0

	for line := range bytes.Lines(text) {
		if bytes.HasPrefix(line, []byte(hashPrefix)) {
			start, end = offset, offset+len(line)
		}

		offset += len(line)
	}

	if start < 0 {
		return text, "", false
	}

	sum := bytes.TrimRight(text[start+len(hashPrefix):end], "\r\n")

	return slices.Concat(text[:start], text[end:]), string(sum), true
}
