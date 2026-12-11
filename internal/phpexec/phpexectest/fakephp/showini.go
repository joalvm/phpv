package main

import (
	"os"
	"strings"
)

// configFilePath is the folder that PHP's build looks in last for a
// php.ini: the Windows folder. php --ini prints it whatever it loaded.
const configFilePath = `C:\Windows`

// iniPathVariable is the environment variable of the fake that stands for
// the registry value IniFilePath below HKEY_LOCAL_MACHINE\SOFTWARE\PHP,
// which names a folder where PHP looks for its php.ini. The real PHP reads
// the registry, which a test cannot write.
const iniPathVariable = "FAKEPHP_INI_FILE_PATH"

// none is what php --ini prints in place of a file or a folder that PHP
// does not have.
const none = "(none)"

// findIni returns the php.ini that PHP loads when it gets no -c, as
// php_init_config does on Windows: the one in the folder that PHPRC names,
// then the one in the folder that the registry value IniFilePath names (see
// iniPathVariable), then the one beside php.exe. A folder without a php.ini
// does not stop the search. It returns "" when no folder holds one.
func findIni(proc process) string {
	for _, dir := range []string{proc.phprc, proc.iniPath, proc.dir} {
		if dir == "" {
			continue
		}

		path := join(dir, "php.ini")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}

	return ""
}

// printIni prints what php --ini prints after PHP started: the folder that
// PHP's build searches last, the php.ini it loaded, the folders it scans for
// more files, and the files it parsed, one on each line after the first,
// each but the last followed by a comma. -n makes PHP read no file, and
// scan no folder.
func printIni(out *strings.Builder, inv invocation, proc process, cfg config) {
	scanned, parsed := none, none

	if !inv.noIni && proc.scanDir != "" {
		scanned = proc.scanDir
	}

	if len(cfg.scanned) > 0 {
		parsed = strings.Join(cfg.scanned, ",\n")
	}

	loaded := cfg.loaded
	if loaded == "" {
		loaded = none
	}

	out.WriteString("Configuration File (php.ini) Path: " + configFilePath + "\n")
	out.WriteString("Loaded Configuration File:         " + loaded + "\n")
	out.WriteString("Scan for additional .ini files in: " + scanned + "\n")
	out.WriteString("Additional .ini files parsed:      " + parsed + "\n")
}
