package i18n

import (
	"embed"
	"testing"

	"github.com/calionauta/gogogo/internal/projectlocales"
)

//go:embed locale/en-US.json locale/pt-BR.json
var testFS embed.FS

func loadTestCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := LoadFS(testFS, []string{"en-US", "pt-BR"}, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoadFSRejectsEmptySupported(t *testing.T) {
	if _, err := LoadFS(testFS, nil, "en-US"); err == nil {
		t.Fatal("empty supported must fail")
	}
}

func TestLookupFallsBackToDefault(t *testing.T) {
	c := loadTestCatalog(t)
	got, ok := c.Lookup("pt-BR", "nav.modules")
	if !ok || got != "Módulos" {
		t.Fatalf("pt-BR lookup = %q, %v", got, ok)
	}
	got, ok = c.Lookup("de", "nav.modules")
	if !ok || got != "Modules" {
		t.Fatalf("unknown locale must fall back, got %q, %v", got, ok)
	}
	if _, ok := c.Lookup("en-US", "no.such.key"); ok {
		t.Fatal("unknown key must miss in both")
	}
}

func TestSupportedReturnsCopy(t *testing.T) {
	c := loadTestCatalog(t)
	sup := c.Supported()
	sup[0] = "mutated"
	if c.Supported()[0] != "en-US" {
		t.Fatal("Supported must return a copy")
	}
}

// TestDefaultFollowsTheLocalesRecord: the catalog fallback is the first tag of
// the tracked record, not a second literal that silently disagrees.
func TestDefaultFollowsTheLocalesRecord(t *testing.T) {
	tags, _ := projectlocales.Resolve(".", "")
	cat := Default()
	if cat.Fallback() != tags[0] {
		t.Fatalf("Default fallback = %q, want record first tag %q", cat.Fallback(), tags[0])
	}
	if len(cat.Supported()) != len(tags) {
		t.Fatalf("Default supports %v, want record %v", cat.Supported(), tags)
	}
}
