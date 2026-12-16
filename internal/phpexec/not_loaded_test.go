package phpexec

import "testing"

func TestNotLoaded_ReadsTheLibraryThatPHPCouldNotLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
		want string
		ok   bool
	}{
		{
			name: "a_dynamic_library_by_its_extension_name",
			line: "Warning: PHP Startup: Unable to load dynamic library 'pdo_firebird' (tried: ext\\pdo_firebird (The specified module could not be found), ext\\php_pdo_firebird.dll (The specified module could not be found)) in Unknown on line 0",
			want: "pdo_firebird", ok: true,
		},
		{
			name: "a_dynamic_library_by_its_dll",
			line: "Warning: PHP Startup: Unable to load dynamic library 'php_redis.dll' (tried: ext\\php_redis.dll (%1 is not a valid Win32 application)) in Unknown on line 0",
			want: "php_redis.dll", ok: true,
		},
		{
			name: "a_dynamic_library_by_its_full_path",
			line: `Warning: PHP Startup: Unable to load dynamic library 'C:\php\ext\php_gd.dll' (tried: C:\php\ext\php_gd.dll (The specified module could not be found)) in Unknown on line 0`,
			want: `C:\php\ext\php_gd.dll`, ok: true,
		},
		{
			name: "a_zend_extension_by_its_dll",
			line: "Warning: Failed loading Zend extension 'php_xdebug.dll' (tried: ext\\php_xdebug.dll (The specified module could not be found)) in Unknown on line 0",
			want: "php_xdebug.dll", ok: true,
		},
		{
			name: "the_line_of_the_log",
			line: "PHP Warning:  PHP Startup: Unable to load dynamic library 'gd' (tried: ext\\gd (x)) in Unknown on line 0",
			want: "gd", ok: true,
		},
		{
			name: "a_library_with_a_space",
			line: "Warning: PHP Startup: Unable to load dynamic library 'C:\\Program Files\\php_gd.dll' (tried: x) in Unknown on line 0",
			want: `C:\Program Files\php_gd.dll`, ok: true,
		},
		{
			name: "a_warning_that_names_no_library",
			line: "Warning: PHP Startup: Invalid library (maybe not a PHP library) 'php_gd.dll' in Unknown on line 0",
		},
		{
			name: "a_deprecation",
			line: "Deprecated: Directive 'track_errors' is deprecated in Unknown on line 0",
		},
		{
			name: "the_words_without_a_quote",
			line: "Warning: PHP Startup: Unable to load dynamic library in Unknown on line 0",
		},
		{
			name: "the_words_with_one_quote",
			line: "Warning: PHP Startup: Unable to load dynamic library 'php_gd.dll (tried: x) in Unknown on line 0",
		},
		{
			name: "the_words_with_no_library_between_the_quotes",
			line: "Warning: PHP Startup: Unable to load dynamic library '' (tried: x) in Unknown on line 0",
		},
		{
			name: "the_words_in_another_case",
			line: "warning: php startup: unable to load dynamic library 'gd' (tried: x)",
		},
		{name: "an_empty_line"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := NotLoaded(tc.line)
			if got != tc.want || ok != tc.ok {
				t.Errorf("NotLoaded(%q) = %q, %v, want %q, %v", tc.line, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestNotLoadedMessage_CutsTheLineAfterTheLibrary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
		want string
		ok   bool
	}{
		{
			name: "a_dynamic_library",
			line: "Warning: PHP Startup: Unable to load dynamic library 'php_pdo_firebird.dll' (tried: ext\\php_pdo_firebird.dll (The specified module could not be found)) in Unknown on line 0",
			want: "Unable to load dynamic library 'php_pdo_firebird.dll'", ok: true,
		},
		{
			name: "a_zend_extension",
			line: "PHP Warning:  Failed loading Zend extension 'php_xdebug.dll' (tried: x) in Unknown on line 0",
			want: "Failed loading Zend extension 'php_xdebug.dll'", ok: true,
		},
		{name: "a_line_that_names_no_library", line: "Deprecated: Directive 'track_errors' is deprecated in Unknown on line 0"},
		{name: "the_words_with_no_library", line: "Warning: PHP Startup: Unable to load dynamic library '' (tried: x)"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := NotLoadedMessage(tc.line)
			if got != tc.want || ok != tc.ok {
				t.Errorf("NotLoadedMessage(%q) = %q, %v, want %q, %v", tc.line, got, ok, tc.want, tc.ok)
			}
		})
	}
}
