package doctor

// withPath returns the fixture whose terminal has the PATH path and no
// other variable.
func (f fixture) withPath(path string) fixture {
	env := map[string]string{"PATH": path}
	f.env = env
	f.options.Getenv = func(name string) string { return env[name] }

	return f
}

// withEnviron returns the fixture whose PHP starts with the variables vars,
// each as name=value, besides one that keeps the environment from being empty.
func (f fixture) withEnviron(vars ...string) fixture {
	environ := append([]string{"PHPV_TESTING=1"}, vars...)
	f.options.Environ = func() []string { return environ }

	return f
}
