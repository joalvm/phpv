package phpini

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestScreens_ExtList(t *testing.T) {
	t.Parallel()

	assertScreen(t, "ext-list", drawnExtensions, "ext", "list")
}

// drawnExtensions returns the scene of the screen ext-list: PHP 8.4.28 and
// 8.5.13 with the DLLs that their official builds ship, a global layer that
// turns on the DLLs that both load, pdo_firebird, whose library is missing,
// and xdebug, which only 8.5 has, and a layer of 8.4 that turns gd off.
func drawnExtensions(t *testing.T) scene {
	t.Helper()

	dlls := []string{
		"bz2", "com_dotnet", "curl", "dba", "enchant", "exif", "ffi", "fileinfo", "ftp", "gd", "gettext", "gmp", "intl", "ldap",
		"mbstring", "mysqli", "odbc", "openssl", "pdo_firebird", "pdo_mysql", "pdo_odbc", "pdo_pgsql", "pdo_sqlite", "pgsql",
		"shmop", "snmp", "soap", "sockets", "sodium", "sqlite3", "sysvshm", "tidy", "xsl", "zip",
	}

	h, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: dlls, zends: []string{"opcache"}},
		"8.5": {dlls: dlls, zends: []string{"xdebug"}},
	})

	writeLayerFile(t, h, "", "[extensions]\ncurl = true\nfileinfo = true\ngd = true\nintl = true\nmbstring = true\nopenssl = true\n"+
		"pdo_firebird = true\nsodium = true\nxdebug = true\nzip = true\n")
	writeLayerFile(t, h, "8.4", "[extensions]\ngd = false\n")

	if _, err := s.refresh(t.Context(), "", false); err != nil {
		t.Fatalf("refresh error = %v", err)
	}

	// PHP 8.4.28 builds in neither of these, and no PHP loads the DLL of
	// pdo_firebird: the library that it needs is not there.
	phpexectest.LeaveOut(t, versionFolder(t, h, "8.4"), "Zend OPcache", "lexbor", "uri")

	for _, minor := range []string{"8.4", "8.5"} {
		phpexectest.CannotLoad(t, versionFolder(t, h, minor), "pdo_firebird")
	}

	return serviceScene(h, s)
}

func TestScreens_ExtEnable(t *testing.T) {
	t.Parallel()

	assertScreen(t, "ext-enable", func(t *testing.T) scene {
		t.Helper()

		dlls := []string{"gd", "pdo_mysql"}
		h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: dlls}, "8.5": {dlls: dlls}})

		writeLayerFile(t, h, "", "[extensions]\ngd = true\n")

		return serviceScene(h, s)
	}, "ext", "enable", "pdo_mysql", "gd")
}

func TestScreens_IniSet(t *testing.T) {
	t.Parallel()

	assertScreen(t, "ini-set", func(t *testing.T) scene {
		t.Helper()

		h, s := newTestService(t)
		writeLayerFile(t, h, "8.5", "[settings]\nmemory_limit = \"-1\"\n")

		return serviceScene(h, s)
	}, "ini", "set", "memory_limit", "512M", "--php", "8.5")
}

func TestScreens_IniGet(t *testing.T) {
	t.Parallel()

	assertScreen(t, "ini-get", func(t *testing.T) scene {
		t.Helper()

		return steppedScene(t, []string{"ini", "set", "memory_limit", "512M", "--php", "8.5"})
	}, "ini", "get", "memory_limit", "--php", "8.5")
}

func TestScreens_IniList(t *testing.T) {
	t.Parallel()

	assertScreen(t, "ini-list", func(t *testing.T) scene {
		t.Helper()

		h, s := newSyncService(t, map[string]syncBuild{"8.4": {}, "8.5": {}})

		shared := map[string]string{
			"mysqlnd.collect_memory_statistics": "1", "opcache.memory_consumption": "128",
			"opcache.preferred_memory_model": "", "opcache.protect_memory": "0",
		}
		phpexectest.Knows(t, versionFolder(t, h, "8.4"), shared)

		shared["max_memory_limit"] = "-1"
		phpexectest.Knows(t, versionFolder(t, h, "8.5"), shared)

		setOK(t, s, directive("", "memory_limit", "-1"))
		setOK(t, s, directive("8.5", "memory_limit", "512M"))

		return serviceScene(h, s)
	}, "ini", "list", "memory")
}

func TestScreens_IniEdit(t *testing.T) {
	t.Parallel()

	assertScreen(t, "ini-edit", func(t *testing.T) scene {
		t.Helper()

		_, s := newSyncService(t, map[string]syncBuild{"8.4": {}, "8.5": {}})
		editor := notepadEditor(platformtest.NewFakeEditor(t, "[extensions]\n\n[settings]\nmemory_limit = \"512M\"\n"))

		return scene{service: s.WithEditor(editor).WithClock(steppingClock()), typed: "sí\n"}
	}, "ini", "edit")
}

func TestScreens_IniImport(t *testing.T) {
	t.Parallel()

	assertScreen(t, "ini-import", func(t *testing.T) scene {
		t.Helper()

		h, s := newSyncService(t, map[string]syncBuild{"8.4": {}, "8.5": {}})
		applyOK(t, s, memoryLimit(), ApplyOptions{})
		handEdit(t, h, "8.5", func(text string) string {
			return strings.Replace(text, "memory_limit = 512M", "memory_limit = 1G", 1) + "upload_max_filesize = 64M\n"
		})

		return scene{service: s.WithClock(steppingClock())}
	}, "ini", "import")
}
