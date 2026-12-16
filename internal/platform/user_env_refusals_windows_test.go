package platform

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestSetFolderVariable_AVariableThatIsNotTextIsAnErrorAndStaysAsItIs(t *testing.T) {
	t.Parallel()

	const name = "PHPV_HOME"

	env, key := throwawayUserEnv(t)
	if err := key.SetDWordValue(name, 7); err != nil {
		t.Fatalf("write a DWORD variable: %v", err)
	}

	written, err := env.SetFolderVariable(name, `C:\phpv`)
	if written || !errors.Is(err, registry.ErrUnexpectedType) {
		t.Errorf("SetFolderVariable on a DWORD = %v, %v, want false and an error that matches registry.ErrUnexpectedType", written, err)
	}

	if value, valueType, err := key.GetIntegerValue(name); err != nil || valueType != registry.DWORD || value != 7 {
		t.Errorf("%s after SetFolderVariable = %d, type %d, %v, want the DWORD 7 untouched", name, value, valueType, err)
	}
}

func TestSetVariable_ANameLongerThanWindowsKeepsIsAnErrorAndWritesNothing(t *testing.T) {
	t.Parallel()

	// A value name holds 16,383 characters at most.
	name := strings.Repeat("N", 16384)

	env, key := throwawayUserEnv(t)

	if err := env.SetVariable(name, `C:\phpv`); err == nil {
		t.Fatalf("SetVariable(a name of %d characters) error = nil, want an error", len(name))
	}

	if names, err := key.ReadValueNames(-1); err != nil || len(names) != 0 {
		t.Errorf("value names after the failed SetVariable = %v, %v, want none", names, err)
	}
}
