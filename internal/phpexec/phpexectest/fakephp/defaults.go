package main

// builtinModules returns the modules that php -n -m lists for PHP 8.5.13
// NTS x64, Zend OPcache included, which 8.5 builds in.
func builtinModules() []string {
	return []string{
		"bcmath", "calendar", "Core", "ctype", "date", "dom", "filter", "hash", "iconv", "json",
		"lexbor", "libxml", "mysqlnd", "pcre", "PDO", "Phar", "random", "readline", "Reflection",
		"session", "SimpleXML", "SPL", "standard", "tokenizer", "uri", "xml", "xmlreader",
		"xmlwriter", "Zend OPcache", "zlib",
	}
}

// builtinZendModules returns the Zend modules that php -n -m lists for
// PHP 8.5.13 NTS x64.
func builtinZendModules() []string {
	return []string{"Zend OPcache"}
}

// defaultSettings returns settings of ini_get_all(null, false) with the
// values that PHP 8.5.13 NTS x64 gives them under -n, nil for null. It
// leaves out those of cliSettings.
func defaultSettings() map[string]any {
	return map[string]any{
		"allow_url_fopen":        "1",
		"date.timezone":          "UTC",
		"default_charset":        "UTF-8",
		"disable_functions":      "",
		"display_errors":         "1",
		"display_startup_errors": "1",
		"error_log":              nil,
		"error_reporting":        nil,
		"extension_dir":          `C:\php\ext`,
		"file_uploads":           "1",
		"include_path":           `.;C:\php\pear`,
		"log_errors":             "0",
		"max_input_vars":         "1000",
		"memory_limit":           "128M",
		"opcache.enable":         "1",
		"opcache.enable_cli":     "0",
		"opcache.jit":            "disable",
		"post_max_size":          "8M",
		"precision":              "14",
		"short_open_tag":         "1",
		"upload_max_filesize":    "2M",
		"zend.assertions":        "1",
	}
}

// cliSettings returns the settings that the CLI gives itself after it reads
// the php.ini (sapi/cli/php_cli.c), so ini_get_all(null, false) reports these
// values whatever the php.ini says. Up to PHP 8.4, register_argc_argv is one
// more.
func cliSettings() map[string]any {
	return map[string]any{
		"html_errors":        "0",
		"implicit_flush":     "1",
		"max_execution_time": "0",
		"max_input_time":     "-1",
		"output_buffering":   "0",
	}
}

// moduleSettings returns, for each module that adds settings, the settings
// it adds to ini_get_all(null, false) once PHP loads it, with the value
// PHP 8.5.13 NTS x64 gives them. A module that is not loaded adds none,
// so php -n does not list them.
func moduleSettings() map[string]map[string]any {
	return map[string]map[string]any{
		"gd": {"gd.jpeg_ignore_warning": "1"},
	}
}
