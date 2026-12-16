package i18n

// The two forms of a text that counts something: <name>_one for a count of
// one, and <name>_many for any other.
const (
	oneSuffix  = "_one"
	manySuffix = "_many"
)

// Plural returns the key of the text that counts n, from the name of the
// count, like versions.updated: versions.updated_one for 1 and
// versions.updated_many for any other number, 0 included. English and
// Spanish count alike; a language with other forms brings its own rule
// here, as the spec says.
func (t *Translator) Plural(name string, n int) string {
	if n == 1 {
		return name + oneSuffix
	}

	return name + manySuffix
}
