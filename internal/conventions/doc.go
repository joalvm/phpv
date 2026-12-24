// Package conventions checks the repository rules that no linter covers:
// the size of a test file, the names of files and packages that promise a
// category instead of a subject, the escape sequences and the symbols that
// would leave the design of the terminal, and a fuzz target that does not
// build on Linux, where CI fuzzes.
//
// The package holds only tests. go test ./... runs them against the
// repository itself, so a rule broken anywhere fails like a broken test,
// and nothing of it is linked into phpv.
package conventions
