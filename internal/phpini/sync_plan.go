package phpini

import (
	"context"

	"github.com/joalvm/phpv/internal/composer"
)

// supply is what one target version has of the extensions: those that its
// PHP builds in, and those that its ext folder has a DLL for.
type supply struct {
	// minor is the version, like 8.5.
	minor string
	// builtIn holds the names that php -n -m lists, as ExtensionName reads
	// them.
	builtIn map[string]bool
	// dlls holds the extensions of its ext folder.
	dlls map[string]extensionKind
}

// syncPlan sorts the names of a project by what the target versions have
// of them.
type syncPlan struct {
	// builtIn are the names that every target version builds in.
	builtIn []string
	// enable are the other names that some target version has a DLL for.
	enable []string
	// needsPECL are the names that some target version neither builds in
	// nor has a DLL for.
	needsPECL []NeedsPECL
}

// planSync sorts names, which are sorted already, by what each of targets
// supplies. It runs PHP with no php.ini in each target, so what it reads
// is what the build holds, and not what a php.ini loads.
func planSync(ctx context.Context, targets []build, names []string) (syncPlan, error) {
	supplies := make([]supply, 0, len(targets))

	for _, b := range targets {
		got, err := b.supply(ctx)
		if err != nil {
			return syncPlan{}, err
		}

		supplies = append(supplies, got)
	}

	plan := syncPlan{builtIn: []string{}, enable: []string{}, needsPECL: []NeedsPECL{}}
	for _, name := range names {
		plan.add(name, supplies)
	}

	return plan, nil
}

// supply returns what b has of the extensions. A PHP that does not run is a
// *PHPError.
func (b build) supply(ctx context.Context) (supply, error) {
	modules, err := b.php().Modules(ctx, "")
	if err != nil {
		return supply{}, &PHPError{Version: b.minor, Err: err}
	}

	dlls, err := readDLLs(b.extDir())
	if err != nil {
		return supply{}, err
	}

	builtIn := make(map[string]bool, len(modules))
	for _, module := range modules {
		builtIn[composer.ExtensionName(module)] = true
	}

	return supply{minor: b.minor, builtIn: builtIn, dlls: dlls}, nil
}

// add sorts name into the plan, by what each of supplies has of it.
func (p *syncPlan) add(name string, supplies []supply) {
	var lacking []string

	everywhere, hasDLL := true, false

	for _, got := range supplies {
		_, dll := got.dlls[name]
		everywhere = everywhere && got.builtIn[name]
		hasDLL = hasDLL || dll

		if !got.builtIn[name] && !dll {
			lacking = append(lacking, got.minor)
		}
	}

	if everywhere {
		p.builtIn = append(p.builtIn, name)

		return
	}

	if hasDLL {
		p.enable = append(p.enable, name)
	}

	if len(lacking) > 0 {
		p.needsPECL = append(p.needsPECL, NeedsPECL{Name: name, Versions: lacking})
	}
}
