//go:build !windows

package platform

import "syscall"

// holdForks stops every program that this program starts, from now until
// the returned function runs. Starting a program takes the write side of
// syscall.ForkLock around the fork, so holding its read side lets a
// program start before holdForks or after the release, and never between.
func holdForks() (release func()) {
	syscall.ForkLock.RLock()

	return syscall.ForkLock.RUnlock
}
