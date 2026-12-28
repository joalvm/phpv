package phpini

import (
	"context"

	"github.com/joalvm/phpv/internal/phpexec"
)

// syncPlan sorts the names of a project by what a version has of them.
type syncPlan struct {
	// builtIn are the names that its PHP builds in.
	builtIn []string
	// enable are the other names that its build has a DLL for.
	enable []string
	// needsPECL are the names that it neither builds in nor has a DLL for.
	needsPECL []NeedsPECL
}

// planSync sorts names, which are sorted already, by what b has of them. It
// runs PHP with no php.ini, so what it reads is what the build holds, and not
// what a php.ini loads. A PHP that does not run is a *PHPError.
func planSync(ctx context.Context, b build, names []string) (syncPlan, error) {
	modules, err := b.php().Modules(ctx, "")
	if err != nil {
		return syncPlan{}, &PHPError{Version: b.minor, Err: err}
	}

	dlls, err := readDLLs(b.extDir())
	if err != nil {
		return syncPlan{}, err
	}

	builtIn := phpexec.ExtensionNames(modules)
	plan := syncPlan{builtIn: []string{}, enable: []string{}, needsPECL: []NeedsPECL{}}

	for _, name := range names {
		_, dll := dlls[name]

		switch {
		case builtIn[name]:
			plan.builtIn = append(plan.builtIn, name)
		case dll:
			plan.enable = append(plan.enable, name)
		default:
			plan.needsPECL = append(plan.needsPECL, NeedsPECL{Name: name, Versions: []string{b.minor}})
		}
	}

	return plan, nil
}
