// Package platform holds what phpv needs from Windows that the standard
// library does not cover: the calls it makes to the operating system, and
// the Windows files it reads, like the PE headers of an executable or a
// DLL, which it reads on every system. Windows code sits in _windows.go
// files, with the other systems in _other.go files, so phpv compiles on
// every system and the rest of phpv never imports golang.org/x/sys.
package platform
