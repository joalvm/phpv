package project

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

func TestSync_ShowsTheScreensOfTheBoxOfExtensions(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	user := m.sit(t, spanish(), dir, "sync")

	user.waitFor("esc salir")
	consoletest.Screen(t, "sync", user.out.String())

	user.press(keyDown, keySpace)
	user.waitFor("enter activa 1")
	consoletest.Screen(t, "sync-unmarked", user.out.String())

	user.press(keyEsc)
	user.finish()
}

func TestSync_ShowsTheScreenOfTheBoxOfExtensionsOfThePHPThatTheUserChose(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	user := m.sit(t, spanish(), dir, "sync")

	user.waitFor("esc salir")
	user.press("v")
	user.waitFor("enter instala y usa PHP 8.3")
	user.press(keyEnter)
	user.waitFor("PHP 8.3.37 instalada y activa.")
	user.waitFor("esc salir")

	// The screen starts at the header of the new PHP, the last one.
	shown := user.out.String()
	header := strings.LastIndex(shown, "SYNC")
	consoletest.Screen(t, "sync-php-chosen", shown[strings.LastIndex(shown[:header], "\n\n")+1:])

	user.press(keyEsc)

	if got := consoletest.Collapsed(consoletest.Shown(user.finish().stdout)); !strings.HasSuffix(strings.TrimSpace(got), "INFO No se activó ninguna extensión.") {
		t.Errorf("leaving the box after a change of PHP ends with:\n%s\nwant it to say only that no extension was turned on", got)
	}
}

// theMachineOfTheBoxes is the machine and the project of the approved screens of
// the boxes: 8.5 is active, 8.4 is installed, and downloads.php.net publishes
// 8.6 to 8.3, which PHP supports in full.
func theMachineOfTheBoxes(t *testing.T) (machine, string) {
	t.Helper()

	dlls := []string{"gd", "intl", "fileinfo", "mbstring", "openssl", "sodium", "zip"}
	m := newMachine(t, "8.5", map[string]build{
		"8.5": {patch: "8.5.13", dlls: dlls},
		"8.4": {patch: "8.4.28", dlls: dlls},
	})
	m.turnOn(t, "fileinfo", "mbstring", "openssl", "sodium", "zip")

	m, server := m.serve(t, publishedAll(t, dlls, "8.6.0", "8.5.13", "8.4.28", "8.3.37")...)
	server.SetSupport(t, map[string]string{"8.6": "stable", "8.5": "stable", "8.4": "stable", "8.3": "stable"})

	manifest := `{"name": "acme/tienda-api", "require": {"php": "^8.3", "ext-intl": "*", "ext-redis": "*",
		"ext-ctype": "*", "ext-json": "*", "ext-tokenizer": "*", "ext-dom": "*", "ext-filter": "*", "ext-hash": "*",
		"ext-iconv": "*", "ext-session": "*", "ext-xml": "*", "ext-zlib": "*",
		"laravel/framework": "^12.0", "lcobucci/jwt": "^5.0", "league/flysystem-local": "^3.0", "phpoffice/phpspreadsheet": "^4.0"}}`
	lock := `{"packages": [
		{"name": "brick/math", "require": {"ext-mbstring": "*"}},
		{"name": "doctrine/inflector", "require": {"ext-mbstring": "*"}},
		{"name": "egulias/email-validator", "require": {"ext-mbstring": "*"}},
		{"name": "intervention/image", "require": {"ext-gd": "*", "ext-mbstring": "*"}},
		{"name": "laravel/framework", "require": {"ext-mbstring": "*", "ext-openssl": "*"}},
		{"name": "lcobucci/jwt", "require": {"ext-sodium": "*"}},
		{"name": "league/flysystem-local", "require": {"ext-fileinfo": "*"}},
		{"name": "maennchen/zipstream-php", "require": {"ext-mbstring": "*"}},
		{"name": "nesbot/carbon", "require": {"ext-fileinfo": "*"}},
		{"name": "phpoffice/phpspreadsheet", "require": {"ext-gd": "*", "ext-zip": "*"}},
		{"name": "symfony/mailer", "require": {"ext-openssl": "*"}},
		{"name": "symfony/mime", "require": {"ext-fileinfo": "*", "ext-mbstring": "*"}}]}`

	return m, projectIn(t, "app", manifest, lock)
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

	m, dir := theMachineOfTheBoxes(t)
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
