package syncwindow

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/screen/window"
	"github.com/joalvm/phpv/internal/versions"
)

// zips returns what stands for downloads.php.net and answers each request for
// a zip with serve, and every other one as the fake server does.
func zips(t *testing.T, serve func(http.ResponseWriter, *http.Request, http.Handler)) func(*phpbuildtest.Server) string {
	t.Helper()

	return func(server *phpbuildtest.Server) string {
		target, err := url.Parse(server.URL)
		if err != nil {
			t.Fatalf("parse the address of the fake server: %v", err)
		}

		forward := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: target.Scheme, Host: target.Host})
		front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, ".zip") {
				forward.ServeHTTP(w, r)

				return
			}

			serve(w, r, forward)
		}))

		t.Cleanup(func() {
			front.CloseClientConnections()
			front.Close()
		})

		return front.URL + target.Path
	}
}

// boxed returns a driver for the box of PHP of the window over s, with the
// cursor moved by keys.
func boxed(t *testing.T, s site, keys ...string) *driver {
	t.Helper()

	return driven(t, press(openSite(t, s, plain()), append([]string{"v"}, keys...)...))
}

// closed reports that the box closed and the tabs read the layers again.
func (d *driver) closed() func() bool {
	return func() bool { return !d.m.box.open && strings.Contains(shown(d.m), "/ search") }
}

// failed reports that the change ended and the box says so.
func (d *driver) failed() func() bool {
	return func() bool { return !d.m.box.work.Running() && strings.Contains(shown(d.m), "ERROR") }
}

func TestModel_ChangesThePHPAndReadsTheProjectAgain(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, key, done, patch string
		installed              []string
		manifest               string
	}{
		{name: "install", done: "PHP 8.3.37 installed and active.", patch: "8.3.37", installed: []string{"8.4.28"}},
		{name: "use", key: "up", done: "PHP 8.4.28 active.", patch: "8.4.28", installed: []string{"8.4.28"}},
		{
			name: "update", done: "PHP 8.4.28 updated and active.", patch: "8.4.28", installed: []string{"8.4.2"},
			manifest: `{"name": "acme/tienda-api", "require": {"php": ">=8.4.10"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := tienda(t)
			m.stand.installed = tt.installed

			if tt.manifest != "" {
				m.manifest, m.lock = tt.manifest, ""
			}

			var keys []string
			if tt.key != "" {
				keys = []string{tt.key}
			}

			d := boxed(t, m.build(t), keys...).press("enter")
			after := d.until(d.closed())

			mustShow(t, after, tt.done, "Active PHP", tt.patch)

			if after.report.PHP.Version != tt.patch {
				t.Errorf("the project has PHP %s, want %s", after.report.PHP.Version, tt.patch)
			}
		})
	}
}

func TestModel_KeepsTheBoxOverAChangeThatFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		serve func(s site) func(http.ResponseWriter, *http.Request, http.Handler)
		want  []string
	}{
		{
			name: "the_network",
			serve: func(site) func(http.ResponseWriter, *http.Request, http.Handler) {
				return func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
					w.WriteHeader(http.StatusInternalServerError)
				}
			},
			want: []string{"ERROR"},
		},
		{
			name: "the_sum",
			serve: func(site) func(http.ResponseWriter, *http.Request, http.Handler) {
				return func(w http.ResponseWriter, _ *http.Request, _ http.Handler) { _, _ = w.Write([]byte("not the zip")) }
			},
			want: []string{"ERROR", "SHA-256"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := tienda(t)
			serve := new(func(http.ResponseWriter, *http.Request, http.Handler))
			m.stand.server = zips(t, func(w http.ResponseWriter, r *http.Request, next http.Handler) { (*serve)(w, r, next) })
			s := m.build(t)
			*serve = tt.serve(s)

			d := boxed(t, s).press("enter")
			after := d.until(d.failed())

			mustShow(t, after, append(tt.want, "Which PHP do you use in this project?")...)
		})
	}
}

// block puts a folder that is not empty at path, in the place of what is there.
func block(path string) {
	_ = os.Remove(path)
	_ = os.MkdirAll(filepath.Join(path, "kept"), 0o750)
}

func TestModel_QuittingInTheMiddleOfADownloadCancelsIt(t *testing.T) {
	t.Parallel()

	arrived := make(chan struct{})

	var once sync.Once

	m := tienda(t)
	m.stand.server = zips(t, func(_ http.ResponseWriter, r *http.Request, _ http.Handler) {
		once.Do(func() { close(arrived) })
		<-r.Context().Done()
	})
	s := m.build(t)

	d := boxed(t, s).press("enter")

	go func() {
		<-arrived
		d.msgs <- keyOf("q")
	}()

	d.until(func() bool { return d.m.strip.Asking() })
	mustShow(t, d.m, "Quit and cancel the change that runs?")
	d.press("y").until(func() bool { return d.quit })

	if _, installed := s.h.Patch("8.3"); installed {
		t.Error("the cancelled download left PHP 8.3 installed")
	}

	if active, err := s.h.Active(); err != nil || active != "8.5" {
		t.Errorf("Active() = %q, %v, want 8.5", active, err)
	}
}

func TestModel_AsksAboutTheVCRuntimeAboveTheFooter(t *testing.T) {
	t.Parallel()

	m := tienda(t)
	m.stand.options = func(o *versions.Options) {
		o.CheckVCRuntime = func(string) (platform.VCRuntime, error) {
			return platform.VCRuntime{
				Needed:    platform.LinkerVersion{Major: 14, Minor: 40},
				Installed: platform.LinkerVersion{Major: 14, Minor: 38},
			}, nil
		}
		o.RunElevated = func(string, []string) (int, error) {
			t.Error("the installer of the VC++ runtime ran")

			return 1, nil
		}
	}

	d := boxed(t, m.build(t)).press("enter")
	d.until(func() bool { return d.m.strip.Asking() })
	mustShow(t, d.m, "Install the latest Visual C++ Redistributable")

	after := d.press("n").until(d.failed())
	mustShow(t, after, "Which PHP do you use in this project?", "14.40")
}

func TestModel_AsksBeforeItDropsChangesThatAreNotSaved(t *testing.T) {
	t.Parallel()

	m := tienda(t)
	s := m.build(t)
	marked := press(openSite(t, s, plain()), "space")

	asked := press(marked, "v", "up", "enter")
	mustShow(t, asked, "The changes that you did not save are dropped. Change PHP?")

	kept := press(asked, "n")
	if !kept.box.open || !kept.config.Changed() {
		t.Errorf("a no does not keep the box and the changes:\n%s", shown(kept))
	}

	d := driven(t, press(kept, "enter")).press("y")
	after := d.until(d.closed())

	if after.config.Changed() || after.report.PHP.Version != "8.4.28" {
		t.Errorf("a yes leaves PHP %s and changes %v:\n%s", after.report.PHP.Version, after.config.Changed(), shown(after))
	}
}

// ending starts the change of the choice of the cursor of the box of m, which
// does not run, and returns the window that it leaves, with what the project
// says after it.
func ending(m Model, after reread) Model {
	next, _ := m.Update(keyOf("enter"))
	m, _ = next.(Model)
	*m.box.after = after

	return m
}

func TestModel_ShowsTheListsOfThePHPThatAFailedChangeLeftActive(t *testing.T) {
	t.Parallel()

	m := press(open(t, tienda(t), plain()), "v", "up")
	left := m.report
	left.PHP.Minor, left.PHP.Version = "8.4", "8.4.28"
	m = ending(m, reread{report: left})

	m = press(send(m, window.FinishedMsg{Change: m.box.work.Change, Err: errors.New("no PATH")}), "esc")

	mustShow(t, m, "in PHP 8.4")
}

func TestModel_EndsWhenTheProjectCannotBeReadAfterAChange(t *testing.T) {
	t.Parallel()

	// A folder in the place of current keeps the new PHP from being the active
	// one, once it is installed, and leaves no active PHP to read.
	m := tienda(t)
	serve := new(func(http.ResponseWriter, *http.Request, http.Handler))
	m.stand.server = zips(t, func(w http.ResponseWriter, r *http.Request, next http.Handler) { (*serve)(w, r, next) })
	s := m.build(t)

	var once sync.Once

	*serve = func(w http.ResponseWriter, r *http.Request, next http.Handler) {
		once.Do(func() { block(s.h.CurrentPath()) })
		next.ServeHTTP(w, r)
	}

	d := boxed(t, s).press("enter")
	after := d.until(func() bool { return d.quit })

	// Why the change failed says more than why the project cannot be read.
	if after.failed == nil || !strings.Contains(after.failed.Error(), "set the junction") {
		t.Errorf("the window ends with %v, want why the change failed:\n%s", after.failed, shown(after))
	}
}

func TestEndOf_SaysWhyTheProjectCannotBeReadAfterAChangeThatSaidNothing(t *testing.T) {
	t.Parallel()

	unread := errors.New("composer.json is gone")

	for _, changed := range []error{nil, console.ErrIncomplete} {
		if got := endOf(changed, unread); !errors.Is(got, unread) {
			t.Errorf("endOf(%v) = %v, want why the project cannot be read", changed, got)
		}
	}
}
