// Package platform holds the calls phpv makes to the operating system that
// the standard library does not cover. Windows code sits in _windows.go
// files, with the other systems in _other.go files, so phpv compiles on
// every system and the rest of phpv never imports golang.org/x/sys.
package platform
