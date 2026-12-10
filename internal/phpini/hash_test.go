package phpini

import (
	"bytes"
	"testing"
)

func TestEdited_IsFalseForARenderedText(t *testing.T) {
	t.Parallel()

	for name, base := range baseVariants(readBase(t)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			text := render(base, testExtensionDir, renderedConfig())

			if Edited(text) {
				t.Errorf("Edited(%q) = true, want false", text)
			}
		})
	}
}

func TestEdited_SeesOneChangedByteAnywhere(t *testing.T) {
	t.Parallel()

	for name, base := range baseVariants(readBase(t)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			text := render(base, testExtensionDir, renderedConfig())

			for i := range text {
				changed := bytes.Clone(text)
				changed[i] ^= 1

				if !Edited(changed) {
					t.Errorf("Edited of the text with byte %d changed from %q = false, want true", i, text[i])
				}
			}
		})
	}
}

func TestEdited_IsTrueWithoutAHashLine(t *testing.T) {
	t.Parallel()

	base := readBase(t)
	rendered := render(base, testExtensionDir, renderedConfig())
	withoutHash, _, _ := cutHashLine(rendered)

	tests := []struct {
		name string
		text []byte
	}{
		{name: "powershell_phpv", text: append(bytes.Clone(base), "extension=gd\nextension=curl\n"...)},
		{name: "hash_line_removed", text: withoutHash},
		{name: "empty", text: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if !Edited(tc.text) {
				t.Errorf("Edited(%q) = false, want true", tc.text)
			}
		})
	}
}

func TestEdited_ReadsTheLastHashLine(t *testing.T) {
	t.Parallel()

	// The block comes after the base, so its hash line is the last one: a
	// hash line in the base, or one added after the block, is not it.
	base := []byte("; phpv-hash: 0123\n[PHP]\nengine = On\n")
	text := render(base, testExtensionDir, renderedConfig())

	if Edited(text) {
		t.Errorf("Edited(%q) = true, want false", text)
	}

	appended := append(bytes.Clone(text), "; phpv-hash: 0123\n"...)
	if !Edited(appended) {
		t.Errorf("Edited(%q) = false, want true", appended)
	}
}
