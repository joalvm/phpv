package phpbuild

import (
	"errors"
	"strings"
	"testing"
	"time"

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
		want     map[string]SupportPeriod
	}{
		{
			name:     "the_sourced_document",
			document: sourced,
			want: map[string]SupportPeriod{
				"8.6": {State: SupportSupported}, "8.4": {State: SupportSupported}, "8.3": {State: SupportSecurity}, "8.1": {State: SupportEOL}, "7.4": {State: SupportEOL},
			},
		},
		{
			name:     "a_state_that_php_adds_one_day",
			document: `[{"branch":"8.7","state":"future"},{"branch":"8.5","state":"stable"}]`,
			want:     map[string]SupportPeriod{"8.7": {State: SupportUnknown}, "8.5": {State: SupportSupported}},
		},
		{
			name:     "a_state_in_other_capitals",
			document: `[{"branch":"8.5","state":"Stable"}]`,
			want:     map[string]SupportPeriod{"8.5": {State: SupportUnknown}},
		},
		{
			name:     "a_null_state_and_a_state_that_is_no_string",
			document: `[{"branch":"8.7","state":null},{"branch":"8.6","state":3},{"branch":"8.5"}]`,
			want:     map[string]SupportPeriod{"8.7": {State: SupportUnknown}, "8.6": {State: SupportUnknown}, "8.5": {State: SupportUnknown}},
		},
		{
			name: "a_branch_that_names_no_minor_version",
			document: `[{"state":"stable"},{"branch":"banana","state":"stable"},{"branch":null,"state":"stable"},{"branch":8.5,"state":"stable"},` +
				`{"branch":"8","state":"stable"},{"branch":"8.5.1","state":"stable"},{"branch":" 8.5","state":"stable"},{"branch":"8.4","state":"eol"}]`,
			want: map[string]SupportPeriod{"8.4": {State: SupportEOL}},
		},
		{
			name:     "fields_phpv_does_not_read",
			document: `[{"branch":"8.5","state":"stable","released":"2025-11-20","tags":["a"]}]`,
			want:     map[string]SupportPeriod{"8.5": {State: SupportSupported}},
		},
		{
			name:     "values_of_the_array_that_are_no_object",
			document: `[1,"8.5",null,[],{"branch":"8.5","state":"security"}]`,
			want:     map[string]SupportPeriod{"8.5": {State: SupportSecurity}},
		},
		{name: "no_branch_at_all", document: `[]`, want: map[string]SupportPeriod{}},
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

func TestFetchSupport_GivesTheDayThatEachStateEnds(t *testing.T) {
	t.Parallel()

	const ends = `"active_support_end":"2027-12-31T00:00:00+00:00","security_support_end":"2029-12-31T00:00:00+00:00"`

	tests := []struct {
		name  string
		entry string
		want  SupportPeriod
	}{
		{name: "full_support", entry: `"state":"stable",` + ends, want: SupportPeriod{State: SupportSupported, Until: "2027-12-31", SecurityUntil: "2029-12-31"}},
		{name: "security_fixes", entry: `"state":"security",` + ends, want: SupportPeriod{State: SupportSecurity, Until: "2029-12-31", SecurityUntil: "2029-12-31"}},
		{name: "no_support", entry: `"state":"eol",` + ends, want: SupportPeriod{State: SupportEOL, SecurityUntil: "2029-12-31"}},
		{name: "a_state_that_is_unknown", entry: `"state":"future",` + ends, want: SupportPeriod{State: SupportUnknown, SecurityUntil: "2029-12-31"}},
		{
			name:  "a_date_that_is_null",
			entry: `"state":"stable","active_support_end":null,"security_support_end":"2029-12-31T00:00:00+00:00"`,
			want:  SupportPeriod{State: SupportSupported, SecurityUntil: "2029-12-31"},
		},
		{name: "a_date_that_is_empty", entry: `"state":"security","security_support_end":""`, want: SupportPeriod{State: SupportSecurity}},
		{name: "a_date_that_is_absent", entry: `"state":"stable"`, want: SupportPeriod{State: SupportSupported}},
		{name: "a_date_without_a_time", entry: `"state":"stable","active_support_end":"2027-12-31"`, want: SupportPeriod{State: SupportSupported}},
		{name: "a_date_that_is_a_number", entry: `"state":"stable","active_support_end":20271231`, want: SupportPeriod{State: SupportSupported}},
		{
			name:  "a_zone_ahead_of_utc_gives_the_day_written_in_it",
			entry: `"state":"stable","active_support_end":"2028-01-01T00:30:00+02:00"`,
			want:  SupportPeriod{State: SupportSupported, Until: "2028-01-01"},
		},
		{
			name:  "a_zone_behind_utc_gives_the_day_written_in_it",
			entry: `"state":"security","security_support_end":"2027-12-31T23:30:00-05:00"`,
			want:  SupportPeriod{State: SupportSecurity, Until: "2027-12-31", SecurityUntil: "2027-12-31"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := &fixtureClient{texts: map[string]string{branchesAt: `[{"branch":"8.5",` + tc.entry + `}]`}}

			got, err := FetchSupport(t.Context(), client, Sources{Branches: branchesAt})
			if err != nil {
				t.Fatalf("FetchSupport() of %s error = %v", tc.entry, err)
			}

			if diff := cmp.Diff(tc.want, got["8.5"]); diff != "" {
				t.Errorf("FetchSupport() of %s (-want +got):\n%s", tc.entry, diff)
			}
		})
	}
}

// FuzzFetchSupport proves that whatever the document holds, a version that
// phpv reads is a minor version, with a state that phpv knows, with no day or
// a whole one of a support that goes on, and with no end of its security fixes
// or a whole day.
func FuzzFetchSupport(f *testing.F) {
	f.Add(sourced)
	f.Add(`[{"branch":"8.5","state":"stable","active_support_end":"2027-12-31T00:00:00+00:00"}]`)
	f.Add(`[{"branch":"8.5","state":"security","security_support_end":"9999-12-31T23:59:59-23:59"}]`)
	f.Add(`[{"branch":"8.5","state":"stable","active_support_end":null},1,null]`)

	f.Fuzz(func(t *testing.T, document string) {
		client := &fixtureClient{texts: map[string]string{branchesAt: document}}

		got, err := FetchSupport(t.Context(), client, Sources{Branches: branchesAt})
		if err != nil {
			return
		}

		for minor, period := range got {
			if !minorPattern.MatchString(minor) {
				t.Errorf("FetchSupport() of %q named %q, which is no minor version", document, minor)
			}

			if !isWholePeriod(period) {
				t.Errorf("FetchSupport() of %q gave %s the support %+v", document, minor, period)
			}
		}
	})
}

// isWholePeriod reports whether period has a state that phpv knows, no day or
// a whole one of a support that goes on, and no end of its security fixes or a
// whole day.
func isWholePeriod(period SupportPeriod) bool {
	if !isDayOrEmpty(period.SecurityUntil) {
		return false
	}

	switch period.State {
	case SupportSupported, SupportSecurity:
	case SupportEOL, SupportUnknown:
		return period.Until == ""
	default:
		return false
	}

	return isDayOrEmpty(period.Until)
}

// isDayOrEmpty reports whether day is empty or a day as YYYY-MM-DD.
func isDayOrEmpty(day string) bool {
	_, err := time.Parse(time.DateOnly, day)

	return day == "" || err == nil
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
		want   map[string]SupportPeriod
	}{
		{name: "before_the_test_sets_any", want: map[string]SupportPeriod{}},
		{
			name:   "states_in_the_words_of_php",
			states: map[string]string{"8.5": "stable", "8.3": "security", "7.4": "eol", "8.7": "future"},
			want:   map[string]SupportPeriod{"8.5": {State: SupportSupported}, "8.3": {State: SupportSecurity}, "7.4": {State: SupportEOL}, "8.7": {State: SupportUnknown}},
		},
		{name: "states_that_replace_the_others", states: map[string]string{"8.5": "eol"}, want: map[string]SupportPeriod{"8.5": {State: SupportEOL}}},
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
