package phpini

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestDiffIni_SaysWhatTheCurrentPHPIniAddsToTheRenderedOne(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		current      string
		rendered     string
		dlls         map[string]extensionKind
		wantImported []ChangedName
		wantLeftOut  []LeftOut
	}{
		{name: "equal_files", current: "a = 1\nextension=gd\n", rendered: "a = 1\nextension=gd\n", dlls: map[string]extensionKind{"gd": normalExtension}},
		{
			name:         "a_new_directive_and_a_changed_one",
			current:      "a = 1\nb = 3\n",
			rendered:     "a = 1\nb = 2\n",
			wantImported: []ChangedName{{Kind: KindSetting, Name: "b", Value: new("3")}},
		},
		{
			name:         "an_extension_that_appears_and_one_that_disappears",
			current:      "extension=gd\n",
			rendered:     "extension=zip\n",
			dlls:         map[string]extensionKind{"gd": normalExtension, "zip": normalExtension},
			wantImported: []ChangedName{{Kind: KindExtension, Name: "gd", Value: new("on")}, {Kind: KindExtension, Name: "zip", Value: new("off")}},
		},
		{
			name:         "two_names_for_one_extension_are_no_difference",
			current:      "extension=php_gd.dll\n",
			rendered:     "extension=gd\n",
			dlls:         map[string]extensionKind{"gd": normalExtension},
			wantImported: nil,
		},
		{
			name:         "an_extension_that_appears_with_its_dll_in_each_kind",
			current:      "extension=gd\nzend_extension=opcache\n",
			dlls:         map[string]extensionKind{"gd": normalExtension, "opcache": zendExtension},
			wantImported: []ChangedName{{Kind: KindExtension, Name: "gd", Value: new("on")}, {Kind: KindExtension, Name: "opcache", Value: new("on")}},
		},
		{
			name:         "an_extension_that_appears_with_no_dll_in_each_form",
			current:      "extension=gd\nzend_extension=opcache\nextension=php_zip.dll\n",
			dlls:         map[string]extensionKind{"zip": normalExtension},
			wantLeftOut:  []LeftOut{{Name: "gd", Reason: LeftOutDLLMissing}, {Name: "opcache", Reason: LeftOutDLLMissing}},
			wantImported: []ChangedName{{Kind: KindExtension, Name: "zip", Value: new("on")}},
		},
		{
			name:         "an_extension_that_disappears_needs_no_dll",
			rendered:     "extension=gd\n",
			wantImported: []ChangedName{{Kind: KindExtension, Name: "gd", Value: new("off")}},
		},
		{
			name:        "an_extension_name_the_layer_refuses",
			current:     "extension=a b\n",
			wantLeftOut: []LeftOut{{Name: "a b", Reason: LeftOutName}},
		},
		{
			name:         "extension_dir_by_hand_stays_out_and_no_extension_dir_says_nothing",
			current:      "extension_dir = \"C:\\php\\ext\"\n",
			rendered:     "extension_dir = \"ext\"\n",
			wantImported: nil,
			wantLeftOut:  []LeftOut{{Name: "extension_dir", Reason: LeftOutReserved}},
		},
		{name: "a_php_ini_with_no_extension_dir", current: "a = 1\n", rendered: "a = 1\nextension_dir = \"ext\"\n"},
		{
			name:        "a_directive_the_edit_removed",
			current:     "a = 1\n",
			rendered:    "a = 1\nb = 2\n",
			wantLeftOut: []LeftOut{{Name: "b", Reason: LeftOutRemoved}},
		},
		{
			name:        "a_path_the_rendered_file_lacks_and_one_it_has",
			current:     "extension=C:\\a.dll\nextension=C:\\b.dll\n",
			rendered:    "extension=C:\\a.dll\n",
			wantLeftOut: []LeftOut{{Name: `C:\b.dll`, Reason: LeftOutPath}},
		},
		{
			name:        "a_conditional_entry_once_for_each_name_and_none_the_rendered_file_has",
			current:     "[PATH=A]\nx = 1\ny = 1\n[PATH=B]\nx = 2\n",
			rendered:    "[PATH=A]\ny = 1\n",
			wantLeftOut: []LeftOut{{Name: "x", Reason: LeftOutSection}},
		},
		{
			name:        "values_no_layer_holds",
			current:     "q = \"a\\\"b\"\nv = \"${HOME}\"\nok = \"$HOME\"\n",
			wantLeftOut: []LeftOut{{Name: "q", Reason: LeftOutValue}, {Name: "v", Reason: LeftOutValue}},
			wantImported: []ChangedName{
				{Kind: KindSetting, Name: "ok", Value: new("$HOME")},
			},
		},
		{
			name:        "a_value_in_several_parts",
			current:     "a = \"one\" \"two\"\nb = 'one' two\nc = 'x\ny'\nd = \"x\nlost = 1\ny\"\n",
			wantLeftOut: []LeftOut{{Name: "a", Reason: LeftOutValue}, {Name: "b", Reason: LeftOutValue}, {Name: "c", Reason: LeftOutValue}, {Name: "d", Reason: LeftOutValue}},
		},
		{
			name:    "a_text_in_quotes_that_php_reads_as_something_else_without_them",
			current: "a = \"None\"\nb = '1 | 2'\nc = \"E_ALL\"\nd = \"PHP_VERSION\"\ne = \"Lax\"\nf = \"128M\"\ng = None\nh = \"C:\\a (b)\"\n",
			wantLeftOut: []LeftOut{
				{Name: "a", Reason: LeftOutQuoted}, {Name: "b", Reason: LeftOutQuoted}, {Name: "c", Reason: LeftOutQuoted}, {Name: "d", Reason: LeftOutQuoted},
			},
			wantImported: []ChangedName{
				{Kind: KindSetting, Name: "e", Value: new("Lax")},
				{Kind: KindSetting, Name: "f", Value: new("128M")},
				{Kind: KindSetting, Name: "g", Value: new("None")},
				{Kind: KindSetting, Name: "h", Value: new(`C:\a (b)`)},
			},
		},
		{
			name:        "a_text_whose_quotes_alone_changed",
			current:     "a = \"None\"\nb = None\n",
			rendered:    "a = None\nb = \"None\"\n",
			wantLeftOut: []LeftOut{{Name: "a", Reason: LeftOutQuoted}},
			wantImported: []ChangedName{
				{Kind: KindSetting, Name: "b", Value: new("None")},
			},
		},
		{
			name:        "left_out_sorted_by_name",
			current:     "[PATH=A]\nz = 1\n",
			rendered:    "m = 1\nextension_dir = \"ext\"\n",
			wantLeftOut: []LeftOut{{Name: "m", Reason: LeftOutRemoved}, {Name: "z", Reason: LeftOutSection}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := diffIni(readIni([]byte(tc.current)), readIni([]byte(tc.rendered)), tc.dlls)

			if len(got.imported) == 0 && len(tc.wantImported) == 0 {
				got.imported = nil
			}

			if len(got.leftOut) == 0 && len(tc.wantLeftOut) == 0 {
				got.leftOut = nil
			}

			if diff := cmp.Diff(tc.wantImported, got.imported); diff != "" {
				t.Errorf("diffIni(%q, %q) imported (-want +got):\n%s", tc.current, tc.rendered, diff)
			}

			if diff := cmp.Diff(tc.wantLeftOut, got.leftOut); diff != "" {
				t.Errorf("diffIni(%q, %q) left out (-want +got):\n%s", tc.current, tc.rendered, diff)
			}
		})
	}
}

func TestIsLayerValue_RefusesWhatNoLayerHolds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		value string
		want  bool
	}{
		{value: "", want: true},
		{value: `C:\php\$x and $HOME`, want: true},
		{value: `a"b`, want: false},
		{value: "a\nb", want: false},
		{value: "a\rb", want: false},
		{value: "${HOME}", want: false},
		{value: "café", want: true},
		{value: "caf\xe9", want: false},
	}

	for _, tc := range tests {
		if got := isLayerValue(tc.value); got != tc.want {
			t.Errorf("isLayerValue(%q) = %t, want %t", tc.value, got, tc.want)
		}
	}
}
