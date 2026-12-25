package installer

import (
	"os"
	"path/filepath"
	"testing"
)

// vocabularyFixture builds the smallest tree that produces all five unit
// states: present (secrets), partial (database, one dir of three), trimmed
// (queue, recorded as removed and gone), absent (search) and unmeasured
// (genkit, which owns no path).
func vocabularyFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/words\n\ngo 1.22\n")
	write("AGENTS.md", "## Trim provenance\n\nremoved: queue\n")
	for _, rel := range []string{"internal/secrets", "internal/db"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestProfileSummaryVocabulary pins the single unit-state vocabulary: exactly
// present|partial|trimmed|absent|unmeasured, the same five words in the
// profile (units and summary counts) and in every advise capability row. A
// near-synonym ("half", "missing", "installed") is a drift, not a style.
func TestProfileSummaryVocabulary(t *testing.T) {
	want := map[string]bool{}
	for _, word := range unitStateOrder {
		want[word] = true
	}
	for _, word := range []string{unitPresent, unitPartial, unitTrimmed, unitAbsent, unitUnmeasured} {
		if !want[word] {
			t.Fatalf("vocabulary %v is missing %q", unitStateOrder, word)
		}
	}
	if len(want) != 5 {
		t.Fatalf("vocabulary = %v, want exactly the five state words", unitStateOrder)
	}

	dir := vocabularyFixture(t)
	p, err := Profile(dir)
	if err != nil {
		t.Fatalf("Profile: %v", err)
	}
	unitState := checkUnitWords(t, p, want)

	s := SummarizeProfile(p)
	if len(s.Counts) != len(unitStateOrder) {
		t.Errorf("summary counts keys = %v, want exactly %v", s.Counts, unitStateOrder)
	}
	total := 0
	for _, word := range unitStateOrder {
		n, ok := s.Counts[word]
		if !ok {
			t.Errorf("summary counts missing %q: %v", word, s.Counts)
		}
		total += n
	}
	if total != len(p.Units) {
		t.Errorf("summary counts sum to %d, want %d units", total, len(p.Units))
	}

	checkAdviseWords(t, dir, s, unitState, want)
}

// checkUnitWords asserts every unit state is one of the five words and that
// the fixture actually produced all of them; returns the id → state map.
func checkUnitWords(t *testing.T, p TreeProfile, want map[string]bool) map[string]string {
	t.Helper()
	seen := map[string]bool{}
	unitState := map[string]string{}
	for _, u := range p.Units {
		if !want[u.State] {
			t.Errorf("unit %s state %q is not one of %v", u.ID, u.State, unitStateOrder)
		}
		seen[u.State] = true
		unitState[u.ID] = u.State
	}
	for word := range want {
		if !seen[word] {
			t.Errorf("fixture never produced state %q — the vocabulary test proves nothing", word)
		}
	}
	return unitState
}

// checkAdviseWords asserts the advise document carries the same summary and
// that every capability row repeats its profile state in the same word; with
// no dir there is no summary and no guessed state.
func checkAdviseWords(t *testing.T, dir string, s ProfileSummary, unitState map[string]string, want map[string]bool) {
	t.Helper()
	doc := buildAdviseIn("", dir)
	if doc.Profile == nil {
		t.Fatal("advise with a dir must carry the profile summary")
	}
	if doc.Profile.Tree != s.Tree || doc.Profile.Module != s.Module {
		t.Errorf("advise profile = %+v, want %+v", doc.Profile, s)
	}
	for _, word := range unitStateOrder {
		if doc.Profile.Counts[word] != s.Counts[word] {
			t.Errorf("advise profile count %q = %d, want %d", word, doc.Profile.Counts[word], s.Counts[word])
		}
	}
	if len(doc.Capabilities) == 0 {
		t.Fatal("empty need must still return the full capability map")
	}
	for _, c := range doc.Capabilities {
		if !want[c.State] {
			t.Errorf("capability %s state %q is not one of %v", c.ID, c.State, unitStateOrder)
		}
		if c.State != unitState[c.ID] {
			t.Errorf("capability %s state %q disagrees with profile unit %q", c.ID, c.State, unitState[c.ID])
		}
	}

	bare := buildAdviseIn("", "")
	if bare.Profile != nil {
		t.Errorf("advise without a dir must omit the profile summary: %+v", bare.Profile)
	}
	for _, c := range bare.Capabilities {
		if c.State != "" {
			t.Errorf("capability %s carries state %q with no dir scanned", c.ID, c.State)
		}
	}
}
