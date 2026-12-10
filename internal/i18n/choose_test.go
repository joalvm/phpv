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
			want: Spanish,
		},
		{
			name: "phpv_lang_english_wins_over_ui",
			env:  map[string]string{"PHPV_LANG": "en"},
			ui:   "es-ES",
			want: English,
		},
		{
			name: "unknown_phpv_lang_is_ignored",
			env:  map[string]string{"PHPV_LANG": "fr", "LANG": "es_ES.UTF-8"},
			want: Spanish,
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
			want: Spanish,
		},
		{
			name: "lc_messages_wins_over_lang",
			env:  map[string]string{"LC_MESSAGES": "en_GB.UTF-8", "LANG": "es_ES.UTF-8"},
			want: English,
		},
		{
			name: "empty_lc_all_and_lc_messages_let_lang_decide",
			env:  map[string]string{"LC_ALL": "", "LC_MESSAGES": "", "LANG": "es_ES.UTF-8"},
			want: Spanish,
		},
		{
			name: "spanish_ui_when_nothing_is_set",
			ui:   "es-MX",
			want: Spanish,
		},
		{
			name: "other_ui_is_english",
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

			if got := Choose(lookup, tc.ui); got != tc.want {
				t.Errorf("Choose(%v, %q) = %q, want %q", tc.env, tc.ui, got, tc.want)
			}
		})
	}
}
