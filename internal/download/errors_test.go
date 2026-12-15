package download

import (
	"errors"
	"testing"
)

func TestErrors_NameTheURLAndWhatWentWrong(t *testing.T) {
	t.Parallel()

	const address = "https://downloads.php.net/~windows/releases/php-8.5.13-nts-Win32-vs17-x64.zip"

	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "status",
			err:  &StatusError{URL: address, Code: 404},
			want: "get " + address + ": status 404",
		},
		{
			name: "checksum",
			err:  &ChecksumError{URL: address, Expected: "aa11", Actual: "bb22"},
			want: "sha256 of " + address + " is bb22, want aa11",
		},
		{
			name: "replace",
			err:  &ReplaceError{URL: address, Dest: "composer.phar", Err: errors.New("rename a b: the file is in use")},
			want: "save " + address + ": rename a b: the file is in use",
		},
		{
			name: "size",
			err:  &SizeError{URL: address, Bound: 536870912},
			want: "the file at " + address + " passes 536870912 bytes",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.err.Error(); got != tc.want {
				t.Errorf("Error() = %q, want %q", got, tc.want)
			}
		})
	}
}
