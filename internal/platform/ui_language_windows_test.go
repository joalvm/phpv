package platform

import (
	"regexp"
	"testing"
)

func TestUserUILanguage_ReturnsALanguageTag(t *testing.T) {
	t.Parallel()

	tag := regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]+)+$`)

	if got := UserUILanguage(); !tag.MatchString(got) {
		t.Errorf("UserUILanguage() = %q, want a tag like es-ES", got)
	}
}
