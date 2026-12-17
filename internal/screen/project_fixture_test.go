package screen

import (
	"testing"
)

// tiendaManifest and tiendaLock are the composer.json and the composer.lock of
// the project of the approved screens: it asks for PHP ^8.3 and 24 extensions,
// of which the fake PHP builds in 16.
const tiendaManifest = `{"name": "acme/tienda-api", "require": {"php": "^8.3", "ext-intl": "*", "ext-redis": "*",
	"ext-ctype": "*", "ext-json": "*", "ext-tokenizer": "*", "ext-dom": "*", "ext-filter": "*", "ext-hash": "*",
	"ext-iconv": "*", "ext-session": "*", "ext-xml": "*", "ext-zlib": "*",
	"laravel/framework": "^12.0", "lcobucci/jwt": "^5.0", "league/flysystem-local": "^3.0", "phpoffice/phpspreadsheet": "^4.0"}}`

const tiendaLock = `{"packages": [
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

// projectScene is the machine of the screens of the tab Project that the owner
// approved: 8.5 active and 8.4 installed, 8.6 to 8.3 published and supported in
// full, the project of tiendaManifest, and five of its extensions on in the
// global layer, so gd and intl are the two that Enter turns on and redis the one
// that comes from PECL.
func projectScene() scene {
	s := approvedScene()
	s.published = []release{
		{patch: "8.6.0", state: "stable"},
		{patch: "8.5.13", state: "stable"},
		{patch: "8.4.28", state: "stable"},
		{patch: "8.3.37", state: "stable", zip: true},
	}
	s.dlls = []string{"gd", "intl", "fileinfo", "mbstring", "openssl", "sodium", "zip"}
	s.global = []string{"fileinfo", "mbstring", "openssl", "sodium", "zip"}
	s.manifest, s.lock = tiendaManifest, tiendaLock

	return s
}

// projectOpen returns the screen of m on the tab Project, once it has read the
// project, in a terminal of width by height.
func projectOpen(t *testing.T, m machine, width, height int) Model {
	t.Helper()

	m.options.Open = Project

	return m.opened(t, width, height)
}
