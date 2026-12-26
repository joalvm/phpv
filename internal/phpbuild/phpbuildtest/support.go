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

// Branch is one entry of the support document, with the fields that the PHP
// project writes. An end that is empty is left out of the entry.
type Branch struct {
	Branch             string `json:"branch"`
	State              string `json:"state"`
	ActiveSupportEnd   string `json:"active_support_end,omitempty"`
	SecuritySupportEnd string `json:"security_support_end,omitempty"`
}

// SetSupport makes the server serve a support document with one entry for
// each branch of states, like 8.5, in the words that the PHP project uses
// for its state: stable, security or eol. A test may give any other word,
// as the PHP project may one day. It replaces the document of an earlier
// call.
func (s *Server) SetSupport(tb testing.TB, states map[string]string) {
	tb.Helper()

	branches := make([]Branch, 0, len(states))
	for _, branch := range slices.Sorted(maps.Keys(states)) {
		branches = append(branches, Branch{Branch: branch, State: states[branch]})
	}

	s.SetBranches(tb, branches...)
}

// SetBranches is SetSupport for a test that also gives the day that each
// support ends.
func (s *Server) SetBranches(tb testing.TB, branches ...Branch) {
	tb.Helper()

	// A nil slice would be a null, which is no support document.
	data, err := json.Marshal(append([]Branch{}, branches...))
	if err != nil {
		tb.Fatalf("write the support document: %v", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.files[BranchesPath] = data
}
