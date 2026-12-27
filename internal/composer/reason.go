package composer

import "github.com/joalvm/phpv/internal/console"

// reason is why something of Composer or of packagist.org failed.
type reason struct {
	// words are those of Composer or of the system, or what text says, in
	// English.
	words string

	// text is the reason when phpv gives it, which reads in the language of
	// the user.
	text console.Text
}

// arg returns r as an argument of the message of an error.
func (r reason) arg() any {
	if r.text.Key == "" {
		return r.words
	}

	return r.text
}

// ownReason returns a reason that phpv gives: words in English, and the text
// of key with args.
func ownReason(words, key string, args ...any) reason {
	return reason{words: words, text: console.Text{Key: key, Args: args}}
}
