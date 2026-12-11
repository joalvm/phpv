//go:build !windows

package platform

import (
	"errors"
	"fmt"
)

// UserEnvironmentKey is the registry key, below HKEY_CURRENT_USER, where
// Windows keeps the user environment.
const UserEnvironmentKey = "Environment"

// UserEnv stands for the user environment that Windows keeps in the
// registry. Other systems have none that phpv changes, so every method
// returns an error that matches errors.ErrUnsupported.
type UserEnv struct{}

// NewUserEnv returns a UserEnv whose methods are unsupported.
func NewUserEnv(_ string) UserEnv {
	return UserEnv{}
}

// PrependPath returns an error that matches errors.ErrUnsupported.
func (UserEnv) PrependPath(_ ...string) (bool, error) {
	return false, fmt.Errorf("change the user PATH: %w", errors.ErrUnsupported)
}

// RemoveFromPath returns an error that matches errors.ErrUnsupported.
func (UserEnv) RemoveFromPath(_ ...string) (bool, error) {
	return false, fmt.Errorf("change the user PATH: %w", errors.ErrUnsupported)
}

// PathEntries returns an error that matches errors.ErrUnsupported.
func (UserEnv) PathEntries() ([]string, error) {
	return nil, fmt.Errorf("read the user PATH: %w", errors.ErrUnsupported)
}

// HasPathFolder returns an error that matches errors.ErrUnsupported.
func (UserEnv) HasPathFolder(_ string) (bool, error) {
	return false, fmt.Errorf("read the user PATH: %w", errors.ErrUnsupported)
}

// SetFolderVariable returns an error that matches errors.ErrUnsupported.
func (UserEnv) SetFolderVariable(_, _ string) (bool, error) {
	return false, fmt.Errorf("save a user variable: %w", errors.ErrUnsupported)
}

// SetVariable returns an error that matches errors.ErrUnsupported.
func (UserEnv) SetVariable(_, _ string) error {
	return fmt.Errorf("save a user variable: %w", errors.ErrUnsupported)
}

// BroadcastEnvironmentChange returns an error that matches
// errors.ErrUnsupported.
func BroadcastEnvironmentChange() error {
	return fmt.Errorf("broadcast the change of the user environment: %w", errors.ErrUnsupported)
}
