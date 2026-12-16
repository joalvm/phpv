package console

// Paint returns text inside the sequence of tone, as a grid paints one of
// its cells when color is on. A plain tone and an empty text come back as
// they are. The caller decides whether color is on.
func Paint(tone Tone, text string) string {
	sequence := toneSequence(tone)
	if sequence == "" || text == "" {
		return text
	}

	return sequence + text + sgrReset
}

// accentSequence starts the accent color, cyan, of the lines of a box and
// of its cursor.
const accentSequence = "\x1b[36m"

// PaintAccent returns text in the accent color, as Paint does for a tone.
// It stands in for a tone of its own until the console has one.
func PaintAccent(text string) string {
	if text == "" {
		return text
	}

	return accentSequence + text + sgrReset
}
