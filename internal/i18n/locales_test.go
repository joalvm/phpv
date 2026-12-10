package i18n

import "testing"

func TestLocales_PassTheCheckAgainstTheList(t *testing.T) {
	t.Parallel()

	fsys, err := locales()
	if err != nil {
		t.Fatalf("locales() error = %v", err)
	}

	problems, err := check(fsys, languages())
	if err != nil {
		t.Fatalf("check(the embedded translation files) error = %v", err)
	}

	if len(problems) != 0 {
		t.Errorf("check(the embedded translation files) = %+v, want no problem", problems)
	}
}
