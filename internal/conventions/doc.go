// Package conventions checks the repository rules that no linter covers:
// the size of a test file, the names of files and packages that promise a
// category instead of a subject, and the escape sequences and the symbols
// that would leave the design of the terminal.
//
// The package holds only tests. go test ./... runs them against the
// repository itself, so a rule broken anywhere fails like a broken test,
// and nothing of it is linked into phpv.
package conventions
