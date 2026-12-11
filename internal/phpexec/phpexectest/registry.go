package phpexectest

// iniPathVariable is the environment variable that the fake PHP reads in
// place of the registry value IniFilePath below
// HKEY_LOCAL_MACHINE\SOFTWARE\PHP. It is the name that package fakephp reads.
const iniPathVariable = "FAKEPHP_INI_FILE_PATH"

// IniFilePath returns the environment entry that makes the fake PHP look for
// its php.ini in folder, after PHPRC and before its own folder, as the real
// PHP does with the registry value IniFilePath, which a test cannot write.
func IniFilePath(folder string) string {
	return iniPathVariable + "=" + folder
}
