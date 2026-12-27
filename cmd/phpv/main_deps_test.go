package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/app"
)

// leftAtZero are the dependencies of app whose zero value is the production
// one, as the comment of each says: a test alone sets them.
func leftAtZero() map[string]bool {
	return map[string]bool{
		"Version": true, "LockWait": true, "PHPWait": true, "Now": true,
		"Sources": true, "VCRuntimeURLs": true, "ComposerURL": true, "PackagistURL": true,
		"Download": true,
	}
}

// Tests give app their own Windows, so a dependency that main forgets shows
// nowhere else: a nil function would stop phpv the day it is called.
func TestMain_GivesAppEveryDependencyThatHasNoZeroValue(t *testing.T) {
	t.Parallel()

	var want []string

	deps := reflect.TypeFor[app.Deps]()
	for i := range deps.NumField() {
		if field := deps.Field(i); field.IsExported() && !leftAtZero()[field.Name] {
			want = append(want, field.Name)
		}
	}

	given := depsOfMain(t)

	var got []string

	for _, name := range want {
		if given[name] {
			got = append(got, name)
		}

		delete(given, name)
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the dependencies that main gives app (-want +got):\n%s", diff)
	}

	for name := range given {
		t.Errorf("main gives app %s, whose zero value is the production one", name)
	}
}

// depsOfMain returns the names of the fields of app.Deps that main sets.
func depsOfMain(t *testing.T) map[string]bool {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	given := map[string]bool{}

	ast.Inspect(file, func(node ast.Node) bool {
		field, ok := node.(*ast.KeyValueExpr)
		if !ok {
			return true
		}

		if name, ok := field.Key.(*ast.Ident); ok {
			given[name.Name] = true
		}

		return true
	})

	return given
}
