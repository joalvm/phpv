// Package installscript holds install.ps1, the script that
// irm https://github.com/joalvm/phpv/releases/latest/download/install.ps1 | iex
// runs, and the tests that run it in Windows PowerShell and in PowerShell 7
// against a fake release page. The release publishes the script as it is.
// No Go code of phpv imports this package.
package installscript
