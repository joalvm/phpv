package phpini

import "testing"

func TestScreens_ExtList(t *testing.T) {
	t.Parallel()

	assertScreen(t, "ext-list", func(t *testing.T) scene {
		t.Helper()

		named := []string{"curl", "fileinfo", "gd", "intl", "mbstring", "openssl", "sodium", "zip"}
		others := []string{
			"bz2", "com_dotnet", "dba", "enchant", "exif", "ffi", "ftp", "gettext", "gmp", "ldap", "mysqli", "odbc", "pdo_mysql",
			"pdo_pgsql", "pgsql", "soap", "sockets", "tidy", "xsl", "zend_test",
		}
		dlls := append(named, others...)

		h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: dlls}, "8.5": {dlls: append([]string{"xdebug"}, dlls...)}})

		writeLayerFile(t, h, "", "[extensions]\ncurl = true\nfileinfo = true\ngd = true\nintl = true\nmbstring = true\nopenssl = true\nsodium = true\nzip = true\n")
		writeLayerFile(t, h, "8.4", "[extensions]\ngd = false\n")
		writeLayerFile(t, h, "8.5", "[extensions]\nxdebug = true\n")

		return serviceScene(h, s)
	}, "ext", "list")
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
