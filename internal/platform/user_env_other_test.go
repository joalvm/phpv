//go:build !windows

package platform

import (
	"errors"
	"testing"
)

func TestUserEnv_IsUnsupportedOutsideWindows(t *testing.T) {
	t.Parallel()

	env := NewUserEnv(UserEnvironmentKey)
	_, prependErr := env.PrependPath("/opt/phpv/bin")
	_, removeErr := env.RemoveFromPath("/opt/phpv/bin")

	_, entriesErr := env.PathEntries()
	_, hasErr := env.HasPathFolder("/opt/phpv/current")
	_, folderErr := env.SetFolderVariable("PHPV_HOME", "/opt/phpv")

	errs := map[string]error{
		"PrependPath":                prependErr,
		"RemoveFromPath":             removeErr,
		"PathEntries":                entriesErr,
		"HasPathFolder":              hasErr,
		"SetFolderVariable":          folderErr,
		"SetVariable":                env.SetVariable("PHPV_HOME", "/opt/phpv"),
		"BroadcastEnvironmentChange": BroadcastEnvironmentChange(),
	}

	for name, err := range errs {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s error = %v, want one that matches errors.ErrUnsupported", name, err)
		}
	}
}
