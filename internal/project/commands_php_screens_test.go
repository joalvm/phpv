package project

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpini"
)

// theReportOfTheBox is the project of the approved screens of the box of
// extensions, compared with the PHP of patch, which is of the minor version
// that its first two numbers say. The screens draw gd as asked for by
// phpoffice/phpspreadsheet and then intervention/image, an order that
// composer.ReadProject never gives, since it sorts the packages by name: no
// folder makes this report, so these tests print the header and the box of
// the report itself.
func theReportOfTheBox(patch string) Report {
	meets := true
	on := func(name string, askers ...string) Extension {
		return Extension{Name: name, State: Active, Layer: phpini.ExtensionOn, RequiredBy: askers}
	}

	return Report{
		Project: "acme/tienda-api",
		PHP:     PHP{Requires: "^8.3", Version: patch, Meets: &meets, Minor: patch[:3], RefusedBy: []Refusal{}},
		Extensions: []Extension{
			{Name: "gd", State: Pending, RequiredBy: []string{"phpoffice/phpspreadsheet", "intervention/image"}},
			{Name: "intl", State: Pending, RequiredBy: []string{"composer.json"}},
			on("fileinfo", "league/flysystem-local", "nesbot/carbon", "symfony/mime"),
			on("mbstring", "laravel/framework", "a/a", "b/b", "c/c", "d/d", "e/e", "f/f"),
			on("openssl", "laravel/framework", "g/g"),
			on("sodium", "lcobucci/jwt"),
			on("zip", "phpoffice/phpspreadsheet"),
			{Name: "redis", State: Missing, RequiredBy: []string{"composer.json"}},
		},
	}
}

func TestSync_ShowsTheScreenOfTheBoxOfExtensionsThatOffersToChangePHP(t *testing.T) {
	t.Parallel()

	user := sitAt(t, spanish(), theReportOfTheBox("8.5.13"), func(c commands, sess *session) error {
		if err := c.printHeader(sess.report, ""); err != nil {
			return err
		}

		_, _, err := c.choose(t.Context(), sess)

		return err
	})

	user.waitFor("esc salir")
	consoletest.Screen(t, "sync", user.out.String())

	user.press(keyEsc)
	user.finish()
}

func TestSync_ShowsTheScreenOfTheBoxOfExtensionsWithOneUnmarked(t *testing.T) {
	t.Parallel()

	user := sitAt(t, spanish(), theReportOfTheBox("8.5.13"), func(c commands, sess *session) error {
		if err := c.printHeader(sess.report, ""); err != nil {
			return err
		}

		_, _, err := c.choose(t.Context(), sess)

		return err
	})

	user.waitFor("enter activa 2")
	user.press(keyDown, keySpace)
	user.waitFor("enter activa 1")
	consoletest.Screen(t, "sync-unmarked", user.out.String())

	user.press(keyEsc)
	user.finish()
}

func TestSync_ShowsTheScreenOfTheBoxOfExtensionsOfThePHPThatTheUserChose(t *testing.T) {
	t.Parallel()

	user := sitAt(t, spanish(), theReportOfTheBox("8.3.37"), func(c commands, sess *session) error {
		if err := c.printHeader(sess.report, ""); err != nil {
			return err
		}

		if err := c.out.Done(doneKeyOf(phpNotInstalled), sess.report.PHP.Version); err != nil {
			return err
		}

		_, _, err := c.choose(t.Context(), sess)

		return err
	})

	user.waitFor("esc salir")
	consoletest.Screen(t, "sync-php-chosen", user.out.String())

	user.press(keyEsc)
	user.finish()
}

// theMachineOfThePHPBox is the machine of the approved screens of the box of
// PHP: 8.5 is active, 8.4 is installed, and downloads.php.net publishes 8.6
// to 8.3, which PHP supports in full.
func theMachineOfThePHPBox(t *testing.T) (machine, string) {
	t.Helper()

	dlls := []string{"gd", "intl", "fileinfo", "mbstring", "openssl", "sodium", "zip"}
	m := newMachine(t, "8.5", map[string]build{
		"8.5": {patch: "8.5.13", dlls: dlls},
		"8.4": {patch: "8.4.28", dlls: dlls},
	})
	m.turnOn(t, "fileinfo", "mbstring", "openssl", "sodium", "zip")

	m, server := m.serve(t, publishedAll(t, dlls, "8.6.0", "8.5.13", "8.4.28", "8.3.37")...)
	server.SetSupport(t, map[string]string{"8.6": "stable", "8.5": "stable", "8.4": "stable", "8.3": "stable"})

	asked := append([]string{"redis", "ctype", "json", "tokenizer", "dom", "filter", "hash", "iconv", "session", "xml", "zlib"}, dlls...)

	return m, projectIn(t, "app", composerWith("acme/tienda-api", "^8.3", asked...), "")
}

// publishedAll returns the builds of the patches as downloads.php.net serves
// them, each with the DLLs.
func publishedAll(t *testing.T, dlls []string, patches ...string) []phpbuildtest.Build {
	t.Helper()

	builds := make([]phpbuildtest.Build, 0, len(patches))
	for _, patch := range patches {
		builds = append(builds, published(t, patch, build{dlls: dlls}))
	}

	return builds
}

func TestSync_ShowsTheScreenOfTheBoxOfPHPThatTheUserOpens(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfThePHPBox(t)
	user := m.sit(t, spanish(), dir, "sync")

	user.waitFor("¿Qué extensiones activo?")
	user.press("v")
	user.waitFor("esc vuelve")
	consoletest.Screen(t, "sync-choose-php", user.out.String())

	user.press(keyEsc)
	user.waitFor("esc salir")
	user.press(keyEsc)
	user.finish()
}

func TestSync_ShowsTheScreenOfTheBoxOfPHPThatOpensByItself(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}, "8.4": {patch: "8.4.28"}})
	m, server := m.serve(t, publishedAll(t, nil, "8.5.13", "8.4.28", "8.3.37", "8.2.36", "8.1.34")...)
	server.SetSupport(t, map[string]string{"8.5": "stable", "8.4": "stable", "8.3": "security", "8.2": "security", "8.1": "eol"})

	asked := []string{"ctype", "json", "tokenizer", "dom", "filter", "hash", "iconv", "session", "xml", "zlib", "gd", "intl"}
	user := m.sit(t, spanish(), projectIn(t, "app", composerWith("acme/tienda-legacy", ">=8.1 <8.5", asked...), ""), "sync")

	user.waitFor("esc sigue con PHP 8.5")
	consoletest.Screen(t, "sync-choose-php-refused", user.out.String())

	user.press(keyEsc)
	user.finish()
}
