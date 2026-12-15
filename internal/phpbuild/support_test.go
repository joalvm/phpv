package phpbuild

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// branchesAt is where the fixture client serves the support document.
const branchesAt = "https://php.test/releases/branches.php"

// sourced is the support document as www.php.net served it on 2026-12-14,
// cut to five of its 25 branches.
const sourced = `[
{"branch":"8.6","state":"stable"},
{"branch":"8.4","state":"stable"},
{"branch":"8.3","state":"security"},
{"branch":"8.1","state":"eol"},
{"branch":"7.4","state":"eol"}
]`

func TestFetchSupport_ReadsTheStateOfEachBranch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		document string
		want     map[string]Support
	}{
		{
			name:     "the_sourced_document",
			document: sourced,
			want: map[string]Support{
				"8.6": SupportSupported, "8.4": SupportSupported, "8.3": SupportSecurity, "8.1": SupportEOL, "7.4": SupportEOL,
			},
		},
		{
			name:     "a_state_that_php_adds_one_day",
			document: `[{"branch":"8.7","state":"future"},{"branch":"8.5","state":"stable"}]`,
			want:     map[string]Support{"8.7": SupportUnknown, "8.5": SupportSupported},
		},
		{
			name:     "a_state_in_other_capitals",
			document: `[{"branch":"8.5","state":"Stable"}]`,
			want:     map[string]Support{"8.5": SupportUnknown},
		},
		{
			name:     "a_null_state_and_a_state_that_is_no_string",
			document: `[{"branch":"8.7","state":null},{"branch":"8.6","state":3},{"branch":"8.5"}]`,
			want:     map[string]Support{"8.7": SupportUnknown, "8.6": SupportUnknown, "8.5": SupportUnknown},
		},
		{
			name: "a_branch_that_names_no_minor_version",
			document: `[{"state":"stable"},{"branch":"banana","state":"stable"},{"branch":null,"state":"stable"},{"branch":8.5,"state":"stable"},` +
				`{"branch":"8","state":"stable"},{"branch":"8.5.1","state":"stable"},{"branch":" 8.5","state":"stable"},{"branch":"8.4","state":"eol"}]`,
			want: map[string]Support{"8.4": SupportEOL},
		},
		{
			name:     "fields_phpv_does_not_read",
			document: `[{"branch":"8.5","state":"stable","released":"2025-11-20","tags":["a"]}]`,
			want:     map[string]Support{"8.5": SupportSupported},
		},
		{
			name:     "values_of_the_array_that_are_no_object",
			document: `[1,"8.5",null,[],{"branch":"8.5","state":"security"}]`,
			want:     map[string]Support{"8.5": SupportSecurity},
		},
		{name: "no_branch_at_all", document: `[]`, want: map[string]Support{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := &fixtureClient{texts: map[string]string{branchesAt: tc.document}}

			got, err := FetchSupport(t.Context(), client, Sources{Branches: branchesAt})
			if err != nil {
				t.Fatalf("FetchSupport() error = %v", err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("FetchSupport() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFetchSupport_FailsNamingTheAddress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		document string
	}{
		{name: "an_html_page", document: "<html><body>Not what you asked</body></html>"},
		{name: "an_empty_body", document: ""},
		{name: "an_object_in_place_of_the_array", document: `{"8.5":"stable"}`},
		{name: "a_null", document: `null`},
		{name: "an_array_that_is_cut", document: `[{"branch":"8.5","state":"stable"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := &fixtureClient{texts: map[string]string{branchesAt: tc.document}}

			got, err := FetchSupport(t.Context(), client, Sources{Branches: branchesAt})
			if err == nil || !strings.Contains(err.Error(), branchesAt) || got != nil {
				t.Errorf("FetchSupport() of %q = %v, %v, want no map and an error that names %s", tc.document, got, err, branchesAt)
			}
		})
	}
}

func TestFetchSupport_FailsWithoutAnAddressAndAsksNobody(t *testing.T) {
	t.Parallel()

	client := &fixtureClient{}

	got, err := FetchSupport(t.Context(), client, Sources{Downloads: testBase, ReleasesJSON: testBase + "releases/releases.json"})
	if !errors.Is(err, errNoBranches) || got != nil || len(client.asked) != 0 {
		t.Errorf("FetchSupport() with no address = %v, %v after asking %v, want no map, errNoBranches and no request", got, err, client.asked)
	}
}

func TestFetchSupport_AsksTheBranchesAddressAndNoOther(t *testing.T) {
	t.Parallel()

	client := &fixtureClient{}
	src := Sources{
		Downloads:    testBase,
		ReleasesJSON: testBase + "releases/releases.json",
		Branches:     branchesAt,
		Mirrors:      []Mirror{{BaseURL: "https://mirror.test/files/"}},
	}

	got, err := FetchSupport(t.Context(), client, src)
	if err == nil || !strings.Contains(err.Error(), branchesAt) || got != nil {
		t.Errorf("FetchSupport() with a document that cannot be read = %v, %v, want no map and an error that names %s", got, err, branchesAt)
	}

	if diff := cmp.Diff([]string{branchesAt}, client.asked); diff != "" {
		t.Errorf("FetchSupport() asked (-want +got):\n%s", diff)
	}
}

func TestFetchSupport_ReadsTheStatesThatATestSetInTheFakeServer(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t)
	src := Sources{Branches: server.BranchesURL()}

	steps := []struct {
		name   string
		states map[string]string
		want   map[string]Support
	}{
		{name: "before_the_test_sets_any", want: map[string]Support{}},
		{
			name:   "states_in_the_words_of_php",
			states: map[string]string{"8.5": "stable", "8.3": "security", "7.4": "eol", "8.7": "future"},
			want:   map[string]Support{"8.5": SupportSupported, "8.3": SupportSecurity, "7.4": SupportEOL, "8.7": SupportUnknown},
		},
		{name: "states_that_replace_the_others", states: map[string]string{"8.5": "eol"}, want: map[string]Support{"8.5": SupportEOL}},
	}

	for _, step := range steps {
		if step.states != nil {
			server.SetSupport(t, step.states)
		}

		got, err := FetchSupport(t.Context(), fastClient(), src)
		if err != nil {
			t.Fatalf("FetchSupport() %s error = %v", step.name, err)
		}

		if diff := cmp.Diff(step.want, got); diff != "" {
			t.Errorf("FetchSupport() %s (-want +got):\n%s", step.name, diff)
		}
	}
}

func TestFetchSupport_FailsWhenTheTestFailsTheFakeServer(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t)
	server.SetSupport(t, map[string]string{"8.5": "stable"})
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	src := Sources{Branches: server.BranchesURL()}

	got, err := FetchSupport(t.Context(), fastClient(), src)
	if err == nil || !strings.Contains(err.Error(), src.Branches) || got != nil {
		t.Errorf("FetchSupport() of a server that fails = %v, %v, want no map and an error that names %s", got, err, src.Branches)
	}
}
