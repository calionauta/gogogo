package recipe

import (
	"strings"
	"testing"
)

// The api source is the one way a reading names a fact this app does not store.
// It must never become an outbound request: the url is a PATH on this app's own
// surface, the owner is a slot in it, and the query half stays empty.
//
// Red-proof: relax any of these rules and the matching case below stops
// reporting, which is the whole reason a declaration is validated before it
// reaches a dashboard.
func TestAPICountContract(t *testing.T) {
	cases := []struct {
		name   string
		metric Metric
		want   string
	}{
		{
			name:   "owner reading",
			metric: Metric{Label: "Feed", Source: CountSourceAPI, URL: "/v1/notifications?subscriberId={owner}"},
		},
		{
			name:   "instance reading",
			metric: Metric{Label: "Runs", Source: CountSourceAPI, URL: "/v1/runs"},
		},
		{
			name:   "host refused",
			metric: Metric{Label: "Feed", Source: CountSourceAPI, URL: "https://example.com/count"},
			want:   "must be a path on this app",
		},
		{
			name:   "protocol-relative refused",
			metric: Metric{Label: "Feed", Source: CountSourceAPI, URL: "//example.com/count"},
			want:   "must be a path on this app",
		},
		{
			name:   "url required",
			metric: Metric{Label: "Feed", Source: CountSourceAPI},
			want:   "needs a url",
		},
		{
			name:   "query refused beside a url",
			metric: Metric{Label: "Feed", Source: CountSourceAPI, URL: "/v1/feed", Query: "SELECT COUNT(*) FROM t"},
			want:   "carries a url, not a query",
		},
		{
			name:   "ownerBinds refused beside a slot",
			metric: Metric{Label: "Feed", Source: CountSourceAPI, URL: "/v1/feed?o={owner}", OwnerBinds: WithoutOwner()},
			want:   "binds the owner through {owner}",
		},
		{
			name:   "unknown source",
			metric: Metric{Label: "Feed", Source: CountSource("prometheus"), Query: "SELECT COUNT(*) FROM t"},
			want:   "must be one of",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problems := strings.Join(MetricProblems(Declaration{Metrics: []Metric{c.metric}}), "; ")
			if c.want == "" {
				if problems != "" {
					t.Fatalf("declaration rejected: %s", problems)
				}
				return
			}
			if !strings.Contains(problems, c.want) {
				t.Fatalf("problems = %q, want one containing %q", problems, c.want)
			}
		})
	}
}

// An api url's owner slot is a value, so it is escaped like one: an owner id
// carrying a slash or a query separator must not become path structure.
func TestAPIPathEscapesTheOwner(t *testing.T) {
	c := Count{Source: CountSourceAPI, URL: "/v1/notifications?subscriberId={owner}"}

	if got, want := c.APIPath("ada"), "/v1/notifications?subscriberId=ada"; got != want {
		t.Fatalf("APIPath = %q, want %q", got, want)
	}
	if got, want := c.APIPath("a/b&c"), "/v1/notifications?subscriberId=a%2Fb%26c"; got != want {
		t.Fatalf("APIPath(escaped) = %q, want %q", got, want)
	}
	if c.APIBindsOwner() != true {
		t.Fatal("APIBindsOwner = false for a url with the owner slot")
	}
	if (Count{URL: "/v1/runs"}).APIBindsOwner() != false {
		t.Fatal("APIBindsOwner = true for a url without the owner slot")
	}
}
