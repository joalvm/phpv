package phpini

import (
	"errors"
	"fmt"
	"testing"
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
