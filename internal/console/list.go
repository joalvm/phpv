package console

import "strings"

// listingLines is how many lines a listing takes at most.
const listingLines = 2

// Listing prints names after the text of key, which is faint: the names that
// fit in two lines, and that there are more when some do not.
func (c *Console) Listing(key string, names []string) error {
	label := marked(c.render(key, nil), ToneFaint)
	label.base = TonePlain

	shown := len(names)
	text := label.spaced(marked(List(protectedAll(names)).String(), TonePlain))

	for len(text.wrap(max(c.stdout.width()-indent, 1))) > listingLines && shown > 1 {
		shown--

		text = label.spaced(marked(Names(protectedAll(names)).FirstIn(c.opts.Translator, shown), TonePlain))
	}

	return c.emit(&c.stdout, blockListing, c.stdout.hanging(strings.Repeat(" ", indent), indent, text))
}

// Legend prints what the marks of a table mean, as a faint block of its own.
func (c *Console) Legend(key string, args ...any) error {
	text := marked(c.render(key, args), ToneFaint)

	return c.emit(&c.stdout, blockLegend, c.stdout.hanging(strings.Repeat(" ", indent), indent, text))
}
