package app_test

import (
	"testing"

	"github.com/joalvm/phpv/internal/platform"
)

// openHomeDoctor is a machine whose phpv folder can be changed by Everyone,
// which Windows names, and by an account that it does not name.
func openHomeDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)
	m.open = []platform.Account{{Name: "Everyone", SID: "S-1-1-0"}, {SID: "S-1-9-4242-9"}}

	return m
}
