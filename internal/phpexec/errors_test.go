package phpexec

import (
	"testing"
	"time"
)

func TestStartupError_Error(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  StartupError
		want string
	}{
		{
			name: "lines",
			err:  StartupError{Exe: `C:\php\php.exe`, Ini: `C:\php\php.ini.tmp`, Lines: []string{"Warning: a", "PHP:  syntax error"}},
			want: `start C:\php\php.exe with C:\php\php.ini.tmp: Warning: a; PHP:  syntax error`,
		},
		{
			name: "no_ini",
			err:  StartupError{Exe: `C:\php\php.exe`, Lines: []string{"Warning: a"}},
			want: `start C:\php\php.exe with no php.ini: Warning: a`,
		},
		{
			name: "as_a_shell_starts_it",
			err:  StartupError{Exe: `C:\php\php.exe`, Shell: true, Lines: []string{"Warning: a"}},
			want: `start C:\php\php.exe with the php.ini that it finds: Warning: a`,
		},
		{
			name: "no_output",
			err:  StartupError{Exe: `C:\php\php.exe`, Ini: `C:\php\php.ini`, ExitCode: -1073741819},
			want: `start C:\php\php.exe with C:\php\php.ini: PHP printed nothing and exited with code -1073741819`,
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

func TestTimeoutError_Error(t *testing.T) {
	t.Parallel()

	err := TimeoutError{Exe: `C:\php\php.exe`, Wait: 30 * time.Second}

	if got, want := err.Error(), `run C:\php\php.exe: it did not end within 30s`; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
