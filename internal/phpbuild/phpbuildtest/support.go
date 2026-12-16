package phpbuildtest

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
)

// BranchesPath is where the server serves its support document, relative
// to URL, for Fail.
const BranchesPath = "branches.php"

// BranchesURL returns the URL of the support document of the server, the
// fake of BranchesURL in package phpbuild. The document names no branch
// until a test calls SetSupport.
func (s *Server) BranchesURL() string {
	return s.URL + BranchesPath
}

// SetSupport makes the server serve a support document with one entry for
// each branch of states, like 8.5, in the words that the PHP project uses
// for its state: stable, security or eol. A test may give any other word,
// as the PHP project may one day. It replaces the document of an earlier
// call.
func (s *Server) SetSupport(tb testing.TB, states map[string]string) {
	tb.Helper()

	type entry struct {
		Branch string `json:"branch"`
		State  string `json:"state"`
	}

	entries := []entry{}

	for _, branch := range slices.Sorted(maps.Keys(states)) {
		entries = append(entries, entry{Branch: branch, State: states[branch]})
	}

	data, err := json.Marshal(entries)
	if err != nil {
		tb.Fatalf("write the support document: %v", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.files[BranchesPath] = data
}
