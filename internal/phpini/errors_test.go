package phpini

import (
	"errors"
	"fmt"
	"testing"

	"github.com/joalvm/phpv/internal/phpexec"
)

func TestLayerError_NamesTheFileTheKeyAndTheRule(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  *LayerError
		want string
	}{
		{
			name: "with_key",
			err:  &LayerError{Path: "global.toml", Key: "memory_limit", Err: ErrDoubleQuote},
			want: "layer global.toml: key memory_limit: a value with a double quote",
		},
		{
			name: "without_key",
			err:  &LayerError{Path: "8.5.toml", Err: ErrSyntax},
			want: "layer 8.5.toml: not valid TOML",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.err.Error(); got != tc.want {
				t.Errorf("%#v.Error() = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

func TestMissingDLLError_NamesTheVersionAndTheDLL(t *testing.T) {
	t.Parallel()

	err := &MissingDLLError{Version: "8.5", Extension: "opcache"}

	if got, want := err.Error(), "version 8.5 has no php_opcache.dll"; got != want {
		t.Errorf("%#v.Error() = %q, want %q", err, got, want)
	}
}

func TestApplyErrors_NameTheVersionsAndTheCause(t *testing.T) {
	t.Parallel()

	startup := &phpexec.StartupError{Exe: "php.exe", Ini: "php.ini", Lines: []string{"Warning: PHP Startup: broken"}}
	renames := errors.New("access denied")

	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "not_installed",
			err:  &NotInstalledError{Version: "8.3"},
			want: "version 8.3 is not installed",
		},
		{
			name: "edited_once",
			err:  &EditedError{Files: []EditedFile{{Version: "8.4", Path: "8.4/php.ini"}}},
			want: "php.ini edited by hand: 8.4 (8.4/php.ini)",
		},
		{
			name: "edited_twice",
			err: &EditedError{Files: []EditedFile{
				{Version: "8.4", Path: "8.4/php.ini"}, {Version: "8.5", Path: "8.5/php.ini"},
			}},
			want: "php.ini edited by hand: 8.4 (8.4/php.ini), 8.5 (8.5/php.ini)",
		},
		{
			name: "check",
			err:  &CheckError{Version: "8.5", Err: startup},
			want: "the new php.ini of 8.5 fails its startup check: " + startup.Error(),
		},
		{
			name: "name",
			err:  &NameError{Name: "g d"},
			want: `name "g d" has something other than letters, digits, _, . and -`,
		},
		{
			name: "unknown_extension",
			err:  &UnknownExtensionError{Name: "nosuch"},
			want: "no installed version has php_nosuch.dll",
		},
		{
			name: "rename",
			err:  &RenameError{Versions: []string{"8.4", "8.5"}, Err: renames},
			want: "versions 8.4, 8.5 kept their old php.ini: access denied",
		},
		{
			name: "php",
			err:  &PHPError{Version: "8.5", Err: renames},
			want: "PHP 8.5 did not run to read its modules and settings: access denied",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.err.Error(); got != tc.want {
				t.Errorf("%#v.Error() = %q, want %q", tc.err, got, tc.want)
			}
		})
	}

	if err := (&CheckError{Version: "8.5", Err: startup}); !errors.Is(err, startup) {
		t.Errorf("errors.Is(%v, its startup error) = false, want true", err)
	}

	if err := (&RenameError{Versions: []string{"8.4"}, Err: renames}); !errors.Is(err, renames) {
		t.Errorf("errors.Is(%v, its rename error) = false, want true", err)
	}

	if err := (&PHPError{Version: "8.5", Err: renames}); !errors.Is(err, renames) {
		t.Errorf("errors.Is(%v, its cause) = false, want true", err)
	}
}

func TestLayerError_MatchesOnlyItsRule(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("apply: %w", &LayerError{Path: "8.5.toml", Key: "gd", Err: ErrExtensionValue})

	if !errors.Is(err, ErrExtensionValue) {
		t.Errorf("errors.Is(%v, ErrExtensionValue) = false, want true", err)
	}

	if errors.Is(err, ErrSyntax) {
		t.Errorf("errors.Is(%v, ErrSyntax) = true, want false", err)
	}
}
