package versions

import (
	"os"
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

func TestScreens_Install(t *testing.T) {
	t.Parallel()

	assertScreen(t, "install", func(t *testing.T) scene {
		t.Helper()

		module := commonDLLs()
		module["intl"] = module["curl"]

		h := newFolder(t, map[string]string{"8.5": "8.5.13"})
		activate(t, h, "8.5")
		writePhar(t, h, "a phar, so phpv offers no Composer")

		opts := installOptions(phpbuildtest.NewServer(t, fakeBuild(t, "8.6.0", "", module)))
		opts.Getenv = pathOf(h.CurrentPath())

		return scene{service: serviceOf(h, opts), typed: typed("sí\n")}
	}, "install", "8.6")
}

func TestScreens_Use(t *testing.T) {
	t.Parallel()

	assertScreen(t, "use", useScene(func(h home.Home, other string) string {
		return h.CurrentPath() + string(os.PathListSeparator) + other
	}), "use", "8.4")
}
