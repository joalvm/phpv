package platform

import "errors"

// ErrNoUserEnvKey reports a UserEnv made with an empty key. An empty name
// is the root of HKEY_CURRENT_USER, not the user environment, so no method
// of such a UserEnv reads or writes the registry.
var ErrNoUserEnvKey = errors.New("the user environment has no registry key name")
