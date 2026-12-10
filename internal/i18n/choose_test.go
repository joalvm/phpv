package i18n

import "testing"

func TestChoose_FollowsTheOrderOfTheSpec(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		ui   string
		want Lang
	}{
		{
			name: "phpv_lang_wins_over_lang",
			env:  map[string]string{"PHPV_LANG": "es", "LANG": "en_US.UTF-8"},
			want: "es",
		},
		{
			name: "phpv_lang_in_capitals",
			env:  map[string]string{"PHPV_LANG": "ES", "LANG": "en_US.UTF-8"},
			want: "es",
		},
		{
			name: "phpv_lang_as_a_language_tag",
			env:  map[string]string{"PHPV_LANG": "es-MX", "LANG": "en_US.UTF-8"},
			want: "es",
		},
		{
			name: "phpv_lang_as_a_locale",
			env:  map[string]string{"PHPV_LANG": "es_PE.UTF-8", "LANG": "en_US.UTF-8"},
			want: "es",
		},
		{
			name: "phpv_lang_english_wins_over_ui",
			env:  map[string]string{"PHPV_LANG": "en"},
			ui:   "es-ES",
			want: English,
		},
		{
			name: "phpv_lang_outside_the_list_is_ignored",
			env:  map[string]string{"PHPV_LANG": "fr", "LANG": "es_ES.UTF-8"},
			want: "es",
		},
		{
			name: "lc_all_c_is_english_over_a_spanish_lang",
			env:  map[string]string{"LC_ALL": "C", "LANG": "es_ES.UTF-8"},
			want: English,
		},
		{
			name: "lc_all_c_is_english_over_a_spanish_ui",
			env:  map[string]string{"LC_ALL": "C"},
			ui:   "es-ES",
			want: English,
		},
		{
			name: "lc_all_wins_over_lang",
			env:  map[string]string{"LC_ALL": "es_MX.UTF-8", "LANG": "en_US.UTF-8"},
			want: "es",
		},
		{
			name: "lc_messages_wins_over_lang",
			env:  map[string]string{"LC_MESSAGES": "en_GB.UTF-8", "LANG": "es_ES.UTF-8"},
			want: English,
		},
		{
			name: "empty_lc_all_and_lc_messages_let_lang_decide",
			env:  map[string]string{"LC_ALL": "", "LC_MESSAGES": "", "LANG": "es_ES.UTF-8"},
			want: "es",
		},
		{
			name: "lang_with_a_modifier",
			env:  map[string]string{"LANG": "es_ES.UTF-8@euro"},
			want: "es",
		},
		{
			name: "lang_outside_the_list_is_english_over_a_spanish_ui",
			env:  map[string]string{"LANG": "fr_FR.UTF-8"},
			ui:   "es-ES",
			want: English,
		},
		{
			name: "ui_language_with_a_region",
			ui:   "es-419",
			want: "es",
		},
		{
			name: "ui_language_outside_the_list_is_english",
			ui:   "fr-FR",
			want: English,
		},
		{
			name: "nothing_at_all_is_english",
			want: English,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lookup := func(name string) string { return tc.env[name] }

			// A list of its own keeps the table true when phpv learns a
			// language, like fr.
			if got := choose([]Lang{English, "es"}, lookup, tc.ui); got != tc.want {
				t.Errorf("choose(en es, %v, %q) = %q, want %q", tc.env, tc.ui, got, tc.want)
			}
		})
	}
}

func TestChoose_ChoosesAnyLanguageOfTheList(t *testing.T) {
	t.Parallel()

	// fr, which the table above ignores, is chosen from each source once
	// the list holds it.
	tests := []struct {
		name string
		env  map[string]string
		ui   string
	}{
		{name: "phpv_lang", env: map[string]string{"PHPV_LANG": "fr", "LANG": "es_ES.UTF-8"}},
		{name: "lc_all", env: map[string]string{"LC_ALL": "fr_FR.UTF-8", "LANG": "es_ES.UTF-8"}},
		{name: "lc_messages", env: map[string]string{"LC_MESSAGES": "fr_CA.UTF-8", "LANG": "es_ES.UTF-8"}},
		{name: "lang", env: map[string]string{"LANG": "fr_BE.UTF-8@euro"}, ui: "es-ES"},
		{name: "ui_language", ui: "fr-FR"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lookup := func(name string) string { return tc.env[name] }

			if got := choose([]Lang{English, "es", "fr"}, lookup, tc.ui); got != "fr" {
				t.Errorf("choose(en es fr, %v, %q) = %q, want %q", tc.env, tc.ui, got, "fr")
			}
		})
	}
}

func TestChoose_SpeaksEveryLanguageOfTheList(t *testing.T) {
	t.Parallel()

	for _, lang := range languages() {
		lookup := func(name string) string {
			if name == "PHPV_LANG" {
				return string(lang)
			}

			return ""
		}

		if got := Choose(lookup, ""); got != lang {
			t.Errorf("Choose(PHPV_LANG=%s) = %q, want %q", lang, got, lang)
		}
	}
}
