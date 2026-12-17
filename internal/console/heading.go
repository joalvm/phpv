package console

// Heading prints the line that opens the full screen: the badge of phpv, and
// the name of what the screen is about after it, strong. The name is printed
// as it is, with no mark of a command in it.
func (c *Console) Heading(name string) error {
	return c.badge(&c.stdout, badgeTopic, "console.badge_phpv", literal(name, ToneStrong))
}

// Chain prints the chain of the errors in err, in English and not
// translated, as a faint line of detail on stdout: for a screen that shows an
// error that phpv did not expect, where there is no --verbose to ask for it.
func (c *Console) Chain(err error) error {
	return c.chain(&c.stdout, err)
}

// chain prints the chain of the errors in err on s, as a block of detail
// lines.
func (c *Console) chain(s *stream, err error) error {
	return c.detail(s, literal("error chain: "+err.Error(), ToneFaint))
}
