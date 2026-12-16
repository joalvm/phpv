package versions

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

func TestCommands_InstallOfAVersionThatPHPNeverPublishedNamesThePublishedOnes(t *testing.T) {
	t.Parallel()

	service := remoteService(t, nil, sourcesOf(remoteServer(t)))

	wantEnglish := commandRun{
		code:   1,
		stderr: consoletest.ErrorBlock("downloads.php.net publishes no build of PHP 9.9 for Windows", "Try one of the published versions: 7.4, 8.4, 8.5"),
	}
	if diff := cmp.Diff(wantEnglish, runCommand(t, i18n.English, service, "install", "9.9"), cmp.AllowUnexported(commandRun{})); diff != "" {
		t.Errorf("phpv install 9.9 (-want +got):\n%s", diff)
	}

	wantSpanish := commandRun{
		code:   1,
		stderr: consoletest.ErrorBlock("downloads.php.net no publica ninguna compilación de PHP 9.9 para Windows", "Prueba con una de las versiones publicadas: 7.4, 8.4, 8.5"),
	}
	if diff := cmp.Diff(wantSpanish, runCommand(t, "es", service, "install", "9.9"), cmp.AllowUnexported(commandRun{})); diff != "" {
		t.Errorf("phpv install 9.9 in Spanish (-want +got):\n%s", diff)
	}

	got := runCommand(t, i18n.English, service, "install", "9.9", "--json")

	wantError := errorBody{
		Code:    "build_not_found",
		Message: "downloads.php.net publishes no build of PHP 9.9 for Windows",
		Hint:    "Try one of the published versions: 7.4, 8.4, 8.5",
	}
	if got.code != 1 || cmp.Diff(wantError, decodeError(t, got)) != "" {
		t.Errorf("phpv install 9.9 --json = exit %d, error %+v, want exit 1 and %+v", got.code, decodeError(t, got), wantError)
	}
}

func TestCommands_InstallOfAVersionWhenPHPPublishesNoneKeepsTheHintToList(t *testing.T) {
	t.Parallel()

	// Each run installs into its own phpv folder: two runs of one folder
	// at once would fight for its lock.
	noneService := func(t *testing.T) func() (*Service, error) {
		t.Helper()

		return remoteService(t, nil, sourcesOf(phpbuildtest.NewServer(t)))
	}

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english", lang: i18n.English,
			want: consoletest.ErrorBlock("downloads.php.net publishes no build of PHP 8.5 for Windows", "See the published versions with phpv list --remote"),
		},
		{
			name: "spanish", lang: "es",
			want: consoletest.ErrorBlock("downloads.php.net no publica ninguna compilación de PHP 8.5 para Windows", "Consulta las versiones publicadas con phpv list --remote"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(commandRun{code: 1, stderr: tc.want}, runCommand(t, tc.lang, noneService(t), "install", "8.5"), cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv install 8.5 (-want +got):\n%s", diff)
			}
		})
	}

	got := runCommand(t, i18n.English, noneService(t), "install", "8.5", "--json")
	if want := "See the published versions with phpv list --remote"; got.code != 1 || decodeError(t, got).Hint != want {
		t.Errorf("phpv install 8.5 --json = exit %d, hint %q, want exit 1 and the hint %q", got.code, decodeError(t, got).Hint, want)
	}
}
