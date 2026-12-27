package versions

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// asked records the keys of the questions that a console asks, and answers
// each with yes.
type asked struct {
	keys []string
	yes  bool
}

func (a *asked) ask(text console.Text) (bool, error) {
	a.keys = append(a.keys, text.Key)

	return a.yes, nil
}

// changing returns a Changer over h that prints into the returned buffer and
// asks through a, on a machine whose downloads.php.net is server and whose
// getcomposer.org is site.
func changing(t *testing.T, h home.Home, server *phpbuildtest.Server, site *composertest.Server, a *asked) (Changer, *bytes.Buffer) {
	t.Helper()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	opts := composerOptions(h, site)
	opts.Sources = sourcesOf(server)
	out := &bytes.Buffer{}
	service := console.New(console.Options{Translator: translator, Stdout: out, Stderr: out, Asker: a.ask})

	return NewChanger(translator, service, serviceOf(h, opts), ErrorTable()), out
}

func TestChanger_AddInstallsAndAsksWhetherToUseItButNotAboutComposer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		answer bool
		active string
	}{
		{name: "yes", answer: true, active: "8.5"},
		{name: "no", answer: false, active: "8.4"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.4": "8.4.15"})
			activate(t, h, "8.4")

			server := phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs()))
			_, site := composerFolder(t)
			a := &asked{yes: tc.answer}
			changer, out := changing(t, h, server, site, a)

			if err := changer.Add(t.Context(), "8.5"); err != nil {
				t.Fatalf("Add(8.5) error = %v", err)
			}

			if want := []string{"versions.install_use_question"}; !slices.Equal(a.keys, want) {
				t.Errorf("Add(8.5) asked %v, want %v", a.keys, want)
			}

			if active, err := h.Active(); err != nil || active != tc.active {
				t.Errorf("active version after Add(8.5) = %q, %v, want %q", active, err, tc.active)
			}

			if !strings.Contains(out.String(), "PHP 8.5.13 installed.") {
				t.Errorf("Add(8.5) printed %q, want it to say that PHP 8.5.13 is installed", out.String())
			}
		})
	}
}

func TestChanger_ActivateMakesTheVersionTheActiveOneAndSaysSo(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.15", "8.5": "8.5.13"})
	activate(t, h, "8.4")

	_, site := composerFolder(t)
	changer, out := changing(t, h, phpbuildtest.NewServer(t), site, &asked{})

	if err := changer.Activate(t.Context(), "8.5"); err != nil {
		t.Fatalf("Activate(8.5) error = %v", err)
	}

	if active, err := h.Active(); err != nil || active != "8.5" {
		t.Errorf("active version = %q, %v, want 8.5", active, err)
	}

	if !strings.Contains(out.String(), "PHP 8.5.13 is the active version.") {
		t.Errorf("Activate(8.5) printed %q, want it to say that PHP 8.5.13 is the active version", out.String())
	}
}

func TestChanger_RemoveRemovesTheVersionAndTheActiveOneStays(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.15", "8.5": "8.5.13"})
	activate(t, h, "8.5")

	_, site := composerFolder(t)
	changer, out := changing(t, h, phpbuildtest.NewServer(t), site, &asked{})

	if err := changer.Remove(t.Context(), "8.4"); err != nil {
		t.Fatalf("Remove(8.4) error = %v", err)
	}

	if minors, err := h.Installed(); err != nil || !slices.Equal(minors, []string{"8.5"}) {
		t.Errorf("installed after Remove(8.4) = %v, %v, want 8.5 only", minors, err)
	}

	if !strings.Contains(out.String(), "PHP 8.4 removed.") {
		t.Errorf("Remove(8.4) printed %q, want it to say that PHP 8.4 was removed", out.String())
	}

	var active *activeVersionError
	if err := changer.Remove(t.Context(), "8.5"); !errors.As(err, &active) {
		t.Errorf("Remove(8.5) of the active version: error = %v, want an *activeVersionError", err)
	}
}

func TestChanger_RemoveComposerRemovesItAsUninstallDoes(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	installedComposer(t, h, "2.11.4")

	changer, out := changing(t, h, phpbuildtest.NewServer(t), site, &asked{})

	if err := changer.RemoveComposer(t.Context()); err != nil {
		t.Fatalf("RemoveComposer() error = %v", err)
	}

	if present, err := h.HasComposer(); err != nil || present {
		t.Errorf("HasComposer() after RemoveComposer() = %v, %v, want false", present, err)
	}

	if !strings.Contains(out.String(), "Composer removed.") {
		t.Errorf("RemoveComposer() printed %q, want it to say that Composer was removed", out.String())
	}
}

func TestChanger_ComposerInstallsItWhenItIsMissingAndUpdatesItOtherwise(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		installed string
		want      string
	}{
		{name: "missing", want: "Composer 2.11.4 installed."},
		{name: "behind", installed: "2.10.1", want: "1 update installed."},
		{name: "current", installed: "2.11.4", want: "Everything is up to date."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, site := composerFolder(t)
			if tc.installed != "" {
				installedComposer(t, h, tc.installed)
			}

			a := &asked{}
			changer, out := changing(t, h, phpbuildtest.NewServer(t), site, a)

			if err := changer.Composer(t.Context()); err != nil {
				t.Fatalf("Composer() error = %v", err)
			}

			if len(a.keys) != 0 || !strings.Contains(collapsed(out.String()), tc.want) {
				t.Errorf("Composer() asked %v and printed %q, want no question and %q", a.keys, out.String(), tc.want)
			}
		})
	}
}

func TestChanger_UpdateAllUpdatesComposerToo(t *testing.T) {
	t.Parallel()

	h, site := composerFolder(t)
	installedComposer(t, h, "2.10.1")

	server := phpbuildtest.NewServer(t, latestBuilds(t)...)
	changer, out := changing(t, h, server, site, &asked{})

	if err := changer.UpdateAll(t.Context()); err != nil {
		t.Fatalf("UpdateAll() error = %v", err)
	}

	if !strings.Contains(collapsed(out.String()), "1 update installed.") {
		t.Errorf("UpdateAll() printed %q, want it to say that 1 update was installed", out.String())
	}
}
