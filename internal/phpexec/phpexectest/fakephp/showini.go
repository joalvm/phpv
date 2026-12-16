package main

import (
	"os"
	"slices"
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

// ansiPathsVariable is the environment variable that makes the fake print
// the paths of the files it loaded and parsed in the ANSI code page
// Windows-1252, as the real PHP does. It is the name that package
// phpexectest sets.
const ansiPathsVariable = "FAKEPHP_ANSI_PATHS"

// none is what php --ini prints in place of a file or a folder that PHP
// does not have.
const none = "(none)"

// findIni returns the php.ini that PHP loads when it gets no -c, as
// php_init_config does on Windows. It looks in the folder that PHPRC names,
// then in the folder that the registry value IniFilePath names (see
// iniPathVariable), then in the folder of php.exe, for a php-cli.ini first:
// one in any of the folders wins over a php.ini in any of them. A folder
// without the file does not stop the search. It returns "" when no folder
// holds one.
func findIni(proc process) string {
	for _, name := range []string{"php-cli.ini", "php.ini"} {
		for _, dir := range []string{proc.phprc, proc.iniPath, proc.dir} {
			if dir == "" {
				continue
			}

			path := join(dir, name)
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				return path
			}
		}
	}

	return ""
}

// printReport prints what the code of -r that reports one start prints, one
// datum on each line after its label: the php.ini that PHP loaded, empty
// when it loaded none; PHP_INI_SCAN_DIR, which is what getenv returns, empty
// when it is not set; each other file that PHP parsed; and each module,
// those of PHP and then those of Zend, so a module that is both comes twice.
// The files are in the ANSI code page when proc asks for it, and the scan
// folder stays as the environment holds it, in UTF-8.
func printReport(out *strings.Builder, proc process, cfg config, started started) {
	out.WriteString("ini:" + proc.printed(cfg.loaded) + "\n")
	out.WriteString("scan:" + proc.scanDir + "\n")

	for _, file := range cfg.scanned {
		out.WriteString("parsed:" + proc.printed(file) + "\n")
	}

	for _, name := range append(slices.Clone(started.modules), started.zendModules...) {
		out.WriteString("module:" + name + "\n")
	}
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

// printed returns path as PHP prints a file it read: in the ANSI code page
// when proc asks for it, and as it is otherwise.
func (p process) printed(path string) string {
	if p.ansi {
		return toANSI(path)
	}

	return path
}
