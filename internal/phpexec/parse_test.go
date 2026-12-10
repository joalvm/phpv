package phpexec

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseModules(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		stdout string
		want   []string
	}{
		{
			name:   "both_sections",
			stdout: "[PHP Modules]\nCore\nxdebug\nbcmath\n\n[Zend Modules]\nXdebug\nZend OPcache\n\n",
			want:   []string{"Core", "Xdebug", "Zend OPcache", "bcmath", "xdebug"},
		},
		{
			name:   "a_module_in_both_sections",
			stdout: "[PHP Modules]\nZend OPcache\ncore\n\n[Zend Modules]\nZend OPcache\n\n",
			want:   []string{"Zend OPcache", "core"},
		},
		{
			name:   "windows_line_ends",
			stdout: "[PHP Modules]\r\nCore\r\n\r\n[Zend Modules]\r\n\r\n",
			want:   []string{"Core"},
		},
		{
			name: "startup_warning_before_the_modules",
			stdout: "\nWarning: PHP Startup: Unable to load dynamic library 'gd' (tried: C:\\php\\ext\\gd (x)) in Unknown on line 0\n" +
				"[PHP Modules]\nCore\n\n[Zend Modules]\n\n",
			want: []string{"Core"},
		},
		{
			name:   "no_zend_modules",
			stdout: "[PHP Modules]\nCore\n\n[Zend Modules]\n\n",
			want:   []string{"Core"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseModules(tc.stdout)
			if err != nil {
				t.Fatalf("parseModules(%q): %v", tc.stdout, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("parseModules(%q) (-want +got):\n%s", tc.stdout, diff)
			}
		})
	}
}

func TestParseModules_RejectsOutputWithoutModules(t *testing.T) {
	t.Parallel()

	for _, stdout := range []string{"", "Core\nbcmath\n", "Could not open input file: -m\n"} {
		if got, err := parseModules(stdout); err == nil {
			t.Errorf("parseModules(%q) = %q, want an error", stdout, got)
		}
	}
}

func TestParseSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		stdout string
		want   map[string]string
	}{
		{
			name:   "values_and_null",
			stdout: `{"memory_limit":"128M","error_log":null,"extension_dir":"C:\\php\\ext"}`,
			want:   map[string]string{"memory_limit": "128M", "error_log": "", "extension_dir": `C:\php\ext`},
		},
		{
			name: "startup_warnings_before_the_json",
			stdout: "\nWarning: PHP Startup: Unable to load dynamic library 'gd' in Unknown on line 0\n" +
				"\nDeprecated: PHP Startup: Directive 'x' is deprecated in Unknown on line 0\n" +
				`{"memory_limit":"96M"}`,
			want: map[string]string{"memory_limit": "96M"},
		},
		{
			name:   "windows_line_ends",
			stdout: "\r\nWarning: a warning\r\n{\"precision\":\"14\"}\r\n",
			want:   map[string]string{"precision": "14"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseSettings(tc.stdout)
			if err != nil {
				t.Fatalf("parseSettings(%q): %v", tc.stdout, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("parseSettings(%q) (-want +got):\n%s", tc.stdout, diff)
			}
		})
	}
}

func TestParseSettings_RejectsOutputWithoutTheJSON(t *testing.T) {
	t.Parallel()

	for _, stdout := range []string{"", "Warning: a warning\n", `{"memory_limit":128}`, `["128M"]`, `{"memory_limit":"128M"`} {
		if got, err := parseSettings(stdout); err == nil {
			t.Errorf("parseSettings(%q) = %v, want an error", stdout, got)
		}
	}
}

func TestStartupProblem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
		want bool
	}{
		{name: "missing_dll", line: "Warning: PHP Startup: Unable to load dynamic library 'gd' (tried: a (b)) in Unknown on line 0", want: true},
		{name: "missing_dll_logged", line: "PHP Warning:  PHP Startup: Unable to load dynamic library 'gd' in Unknown on line 0", want: true},
		{name: "missing_zend_extension", line: "Warning: Failed loading Zend extension 'xdebug' (tried: a (b)) in Unknown on line 0", want: true},
		{name: "syntax_error", line: "PHP:  syntax error, unexpected ')' in C:\\php\\php.ini on line 2", want: true},
		{name: "startup_notice", line: "Notice: PHP Startup: something in Unknown on line 0", want: true},
		{name: "deprecation", line: "Deprecated: PHP Startup: Directive 'report_memleaks' is deprecated in Unknown on line 0"},
		{name: "deprecation_logged", line: "PHP Deprecated:  PHP Startup: Enabling session.use_trans_sid INI setting is deprecated in Unknown on line 0"},
		{name: "the_one_of_echo", line: "1"},
		{name: "notice", line: "Notice: something else in Unknown on line 0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := startupProblem(tc.line); got != tc.want {
				t.Errorf("startupProblem(%q) = %t, want %t", tc.line, got, tc.want)
			}
		})
	}
}
