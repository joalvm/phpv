package console

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
)

func TestBlocks_AnAsideGoesOnItsBadgeUnderTheFirstLetterOfItsText(t *testing.T) {
	t.Parallel()

	texts := blockTexts()
	texts["fake.aside"] = "Its DLL comes from PECL."

	tests := []struct {
		name  string
		color bool
		want  string
	}{
		{name: "without_color", want: "\n  WARNING  PHP 8.4.28 was kept.\n           Its DLL comes from PECL.\n"},
		{
			name: "with_color", color: true,
			want: "\n  \x1b[1;38;5;16;43m WARNING \x1b[0m  PHP 8.4.28 was kept.\n             \x1b[90mIts DLL comes from PECL.\x1b[0m\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, _ := blocksConsole(Options{Translator: texts, Color: tc.color})

			for _, step := range []func() error{
				func() error { return c.Warning("fake.kept", "8.4.28") },
				func() error { return c.Aside("fake.aside") },
			} {
				if err := step(); err != nil {
					t.Fatalf("print a block: %v", err)
				}
			}

			if stdout.String() != tc.want {
				t.Errorf("Warning() and Aside() = %q, want %q", stdout.String(), tc.want)
			}
		})
	}
}

func TestBlocks_AnAsideThatNoBadgePrecedesIsADetailLine(t *testing.T) {
	t.Parallel()

	texts := blockTexts()
	texts["fake.aside"] = "Its DLL comes from PECL."

	c, stdout, _ := blocksConsole(Options{Translator: texts})

	for _, step := range []func() error{
		func() error { return c.Warning("fake.kept", "8.4.28") },
		func() error { return c.Next("fake.use_it", "8.4") },
		func() error { return c.Aside("fake.aside") },
	} {
		if err := step(); err != nil {
			t.Fatalf("print a block: %v", err)
		}
	}

	want := "\n  WARNING  PHP 8.4.28 was kept.\n\n  → Use it with phpv use 8.4\n\n  Its DLL comes from PECL.\n"
	if stdout.String() != want {
		t.Errorf("an Aside after a next step = %q, want %q", stdout.String(), want)
	}
}

func TestMarks_ATonedArgumentKeepsItsToneInATextOfAnother(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.says"] = "PHP says: %s"

	tests := []struct {
		name  string
		color bool
		value Toned
		want  string
	}{
		{name: "quote_without_color", value: Quote("Unable to load 'php_gd.dll'"), want: "\n  PHP says: Unable to load 'php_gd.dll'\n"},
		{
			name: "quote_with_color", color: true, value: Quote("Unable to load 'php_gd.dll'"),
			want: "\n  \x1b[90mPHP says: \x1b[0mUnable to load 'php_gd.dll'\n",
		},
		{
			name: "name_with_color", color: true, value: Name("acme/shop"),
			want: "\n  \x1b[90mPHP says: \x1b[0m\x1b[1macme/shop\x1b[0m\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, _ := blocksConsole(Options{Translator: texts, Color: tc.color})
			if err := c.Detail("fake.says", tc.value); err != nil {
				t.Fatalf("Detail() error = %v", err)
			}

			if stdout.String() != tc.want {
				t.Errorf("Detail(%+v) = %q, want %q", tc.value, stdout.String(), tc.want)
			}
		})
	}
}

func TestMarks_ATonedArgumentThatBringsMarksMarksNothing(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.says"] = "PHP says: %s"

	// The text brings a mark of each kind, a protected space and a command.
	line := "to `php_gd.dll` \ue100\ue0ff\ue000"

	c, stdout, _ := blocksConsole(Options{Translator: texts, Color: true})
	if err := c.Detail("fake.says", Quote(line)); err != nil {
		t.Fatalf("Detail() error = %v", err)
	}

	want := "\n  \x1b[90mPHP says: \x1b[0mto `php_gd.dll` \ufffd\ufffd\ufffd\n"
	if stdout.String() != want {
		t.Errorf("Detail(Quote(%q)) = %q, want %q", line, stdout.String(), want)
	}
}

func TestMarks_ATonedArgumentStaysWholeOnALineOfItsOwn(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.says"] = "PHP says: %s"

	long := "Unable to load dynamic library 'php_pdo_firebird.dll' (tried: ext/php_pdo_firebird.dll (The specified module could not be found))"

	c, stdout, _ := blocksConsole(Options{Translator: texts})
	if err := c.Detail("fake.says", Quote(long)); err != nil {
		t.Fatalf("Detail() error = %v", err)
	}

	if want := "\n  PHP says:\n  " + long + "\n"; stdout.String() != want {
		t.Errorf("Detail(Quote(long)) = %q, want %q", stdout.String(), want)
	}
}

func TestTopic_EveryBadgeSaysItsWordInBothLanguages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		badge  Badge
		en, es string
	}{
		{BadgePHP, "PHP", "PHP"},
		{BadgeExtensions, "EXTENSIONS", "EXTENSIONES"},
		{BadgeSettings, "SETTINGS", "AJUSTES"},
		{BadgeDoctor, "DOCTOR", "DOCTOR"},
		{BadgeSync, "SYNC", "SYNC"},
	}

	for _, tc := range tests {
		for lang, word := range map[i18n.Lang]string{i18n.English: tc.en, "es": tc.es} {
			t.Run(string(lang)+"_"+tc.en, func(t *testing.T) {
				t.Parallel()

				translator, err := i18n.New(lang)
				if err != nil {
					t.Fatal(err)
				}

				c, stdout, _ := blocksConsole(Options{Translator: translator})
				if err := c.Topic(tc.badge, "console.badge_phpv"); err != nil {
					t.Fatalf("Topic() error = %v", err)
				}

				if want := "\n  " + word + "  PHPV\n"; stdout.String() != want {
					t.Errorf("Topic(%q) in %s = %q, want %q", tc.badge, lang, stdout.String(), strings.TrimSpace(want))
				}
			})
		}
	}
}
