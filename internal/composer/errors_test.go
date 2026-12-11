package composer

import (
	"errors"
	"fmt"
	"testing"
)

func TestIsLauncherInUse_FindsTheErrorOfAnInUseLauncherAnywhereInTheChain(t *testing.T) {
	t.Parallel()

	inUse := &launcherInUseError{path: "composer.exe", err: errors.New("a sharing violation")}

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "the_launcher_in_use", err: inUse, want: true},
		{name: "the_launcher_in_use_wrapped", err: fmt.Errorf("refresh: %w", inUse), want: true},
		{name: "composer_phar_in_use", err: &inUseError{path: "composer.phar", err: errors.New("a sharing violation")}},
		{name: "another_error", err: errors.New("the disk is full")},
		{name: "no_error", err: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := IsLauncherInUse(tc.err); got != tc.want {
				t.Errorf("IsLauncherInUse(%v) = %t, want %t", tc.err, got, tc.want)
			}
		})
	}
}
