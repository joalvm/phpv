package versions

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestCommands_InstallSaysThatAProgramHoldsTheNewBuild(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		lang i18n.Lang
		want string
	}{
		{
			lang: i18n.English,
			want: consoletest.ErrorBlock("Another program holds the new files of PHP 8.5, so Windows does not let phpv put them in place", "An antivirus may be checking them. Wait a moment, then run the command again"),
		},
		{
			lang: "es",
			want: consoletest.ErrorBlock("Otro programa tiene en uso los archivos nuevos de PHP 8.5, así que Windows no deja que phpv los ponga en su lugar", "Puede ser un antivirus que los revisa. Espera un momento y vuelve a ejecutar el comando"),
		},
	} {
		t.Run(string(tc.lang), func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, nil)
			opts := installOptions(phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs())))

			// The antivirus opens the php.exe as soon as phpv extracted it.
			opts.CheckVCRuntime = func(phpExe string) (platform.VCRuntime, error) {
				platformtest.HoldOpen(t, phpExe)

				return enoughRuntime(phpExe)
			}

			got := runCommand(t, tc.lang, serviceOf(h, opts), "install", "8.5")
			if got.code != 1 || got.stderr != tc.want {
				t.Errorf("phpv install 8.5 with its new php.exe held = exit %d, stderr %q, want exit 1 and %q", got.code, got.stderr, tc.want)
			}
		})
	}
}
