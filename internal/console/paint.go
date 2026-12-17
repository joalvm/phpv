package console

// Tone is how a text looks when the console shows color.
type Tone int

// The tones. With color off, every tone looks like TonePlain.
const (
	// TonePlain is the color of the terminal.
	TonePlain Tone = iota
	// ToneStrong is bold, for a header.
	ToneStrong
	// ToneGood is green, for what is on or fine.
	ToneGood
	// ToneBad is red, for what is off or broken.
	ToneBad
	// ToneWarning is yellow, for what needs a look.
	ToneWarning
	// ToneFaint is dim, for what is not there.
	ToneFaint
	// ToneAccent is cyan, for a command that a text tells to run.
	ToneAccent
	// ToneRule is dimmer than ToneFaint, for the dots and the lines that lead
	// the eye and say nothing.
	ToneRule
)

// sgrReset ends the sequence of a tone.
const sgrReset = "\x1b[0m"

// sgr returns the sequence that starts the display attributes codes, which
// are the numbers of SGR separated by semicolons.
func sgr(codes string) string {
	return "\x1b[" + codes + "m"
}

// Paint returns text inside the sequence of tone. A plain tone and an empty text come back as
// they are. The caller decides whether color is on.
func Paint(tone Tone, text string) string {
	sequence := toneSequence(tone)
	if sequence == "" || text == "" {
		return text
	}

	return sequence + text + sgrReset
}

// toneSequence returns the SGR sequence that starts tone, and none for a
// plain one. The tones are those of "Color" in the terminal spec: they
// use the 16 colors of the terminal, with the bright red, and dim the faint
// one for a rule.
func toneSequence(tone Tone) string {
	if codes := toneCodes(tone); codes != "" {
		return sgr(codes)
	}

	return ""
}

// toneCodes returns the SGR codes of tone, and none for a plain one.
func toneCodes(tone Tone) string {
	switch tone {
	case ToneStrong:
		return "1"
	case ToneGood:
		return "32"
	case ToneBad:
		return "91"
	case ToneWarning:
		return "33"
	case ToneFaint:
		return "90"
	case ToneAccent:
		return "36"
	case ToneRule:
		return "2;90"
	case TonePlain:
		return ""
	}

	return ""
}
