// Package lines is a fixture of the line counter. Seven of its lines hold
// code; the others hold only comments or nothing.
package lines

/*
A block comment
over three lines.
*/

const query = `first
second
third`

var answer = 42 // A comment after code.

var flag = true /* A comment that starts after code
and ends on a line of its own. */

// A comment line.
func double(n int) int { return n * 2 }
