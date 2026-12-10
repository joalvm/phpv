// Package conventions checks the repository rules that no linter covers:
// the size of a test file, and the names of files and packages that
// promise a category instead of a subject.
//
// The package holds only tests. go test ./... runs them against the
// repository itself, so a rule broken anywhere fails like a broken test,
// and nothing of it is linked into phpv.
package conventions
