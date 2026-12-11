//go:build e2e && windows

package app_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sync"
	"testing"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// zipsVariable names the folder where the real end-to-end tests keep the
// zips of the PHP builds between runs. Without it, nothing is cached.
const zipsVariable = "PHPV_E2E_ZIPS"

// zipCache is a local proxy in front of downloads.php.net. It passes
// every request through, and keeps each zip in dir, when dir is not "",
// so a later run reads it from there. phpv checks a zip from the cache
// against the live sha256sum.txt all the same: the listings and the
// checksums are never cached.
type zipCache struct {
	t     *testing.T
	dir   string
	proxy *httputil.ReverseProxy

	mu   sync.Mutex
	used map[string]bool
	hits int
}

// startZipCache starts the proxy and returns the base URL of the PHP
// builds behind it, as phpbuild.DownloadsURL is the base URL of the real
// ones.
func startZipCache(t *testing.T) string {
	t.Helper()

	upstream, err := url.Parse(phpbuild.DownloadsURL)
	if err != nil {
		t.Fatal(err)
	}

	c := &zipCache{t: t, dir: os.Getenv(zipsVariable), used: map[string]bool{}}
	if c.dir != "" {
		if err := os.MkdirAll(c.dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	c.proxy = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: upstream.Scheme, Host: upstream.Host})
		},
		ModifyResponse: c.keep,
	}

	server := httptest.NewServer(c)

	t.Cleanup(func() {
		server.Close()
		c.tidy()
	})

	return server.URL + upstream.Path
}

func (c *zipCache) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, ok := zipName(r)
	if !ok {
		c.proxy.ServeHTTP(w, r)

		return
	}

	cached := c.cached(name)
	if cached == "" {
		c.t.Logf("%s comes from downloads.php.net", name)
		c.proxy.ServeHTTP(w, r)

		return
	}

	c.t.Logf("%s comes from the cache", name)
	http.ServeFile(w, r, cached)
}

// zipName returns the name of the zip that r asks for, and whether r asks
// for one: a GET of a plain file name that ends in .zip.
func zipName(r *http.Request) (string, bool) {
	name := path.Base(r.URL.Path)

	return name, r.Method == http.MethodGet && filepath.Ext(name) == ".zip" && filepath.Base(name) == name
}

// cached notes that phpv asked for the zip name, and returns where the
// cache holds it, or "" when it does not.
func (c *zipCache) cached(name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.used[name] = true

	if c.dir == "" {
		return ""
	}

	cached := filepath.Join(c.dir, name)
	if info, err := os.Stat(cached); err != nil || !info.Mode().IsRegular() {
		return ""
	}

	c.hits++

	return cached
}

// keep makes the body of a whole zip from downloads.php.net go to the
// cache too, as the proxy passes it to phpv.
func (c *zipCache) keep(resp *http.Response) error {
	name, ok := zipName(resp.Request)
	if c.dir == "" || !ok || resp.StatusCode != http.StatusOK {
		return nil
	}

	dest := filepath.Join(c.dir, name)

	part, err := os.Create(dest + ".part")
	if err != nil {
		return fmt.Errorf("start the cached copy of %s: %w", name, err)
	}

	resp.Body = &teeBody{body: resp.Body, part: part, dest: dest, t: c.t}

	return nil
}

// tidy leaves in the cache the zips of a run that passed, and only them.
// After a failure it drops the zips that the run used instead, so one
// that may have caused it comes from downloads.php.net next time.
func (c *zipCache) tidy() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir == "" {
		c.t.Logf("%s is not set, so the %d zips came from downloads.php.net", zipsVariable, len(c.used))

		return
	}

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		c.t.Errorf("read the cache of zips: %v", err)

		return
	}

	for _, entry := range entries {
		if c.used[entry.Name()] == c.t.Failed() {
			if err := os.Remove(filepath.Join(c.dir, entry.Name())); err != nil {
				c.t.Errorf("tidy the cache of zips: %v", err)
			}
		}
	}

	c.t.Logf("%d of %d zips came from the cache in %s", c.hits, len(c.used), c.dir)
}

// teeBody writes a zip to part as the proxy reads it, and renames part to
// dest once the whole zip arrived. A cut zip leaves nothing behind.
type teeBody struct {
	body  io.ReadCloser
	part  *os.File
	dest  string
	t     *testing.T
	whole bool
	err   error
}

func (b *teeBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if n > 0 && b.err == nil {
		_, b.err = b.part.Write(p[:n])
	}

	if errors.Is(err, io.EOF) {
		b.whole = true
	}

	return n, err
}

func (b *teeBody) Close() error {
	err := errors.Join(b.body.Close(), b.part.Close())

	if b.whole && b.err == nil && err == nil {
		err = os.Rename(b.part.Name(), b.dest)
	} else {
		err = errors.Join(err, b.err, os.Remove(b.part.Name()))
	}

	if err != nil {
		b.t.Errorf("keep %s in the cache of zips: %v", filepath.Base(b.dest), err)
	}

	return err
}
