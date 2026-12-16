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
