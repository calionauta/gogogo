package config

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/calionauta/gogogo/internal/projectlocales"
)

// TestLocalesRecordIsFoundFromTheDataDir is the deployment layout: a binary run
// from anywhere with DATA_DIR inside the tree must still read the product's
// declared languages. Reading only "." silently served the template default.
func TestLocalesRecordIsFoundFromTheDataDir(t *testing.T) {
	root := t.TempDir()
	if _, err := projectlocales.Write(root, []string{"en", "fr", "de"}); err != nil {
		t.Fatal(err)
	}
	c := &Config{DataDir: filepath.Join(root, "data")}
	got := c.localesFromRecord()
	if !slices.Contains(got, "fr") || !slices.Contains(got, "de") {
		t.Fatalf("localesFromRecord = %v, want the record next to DATA_DIR", got)
	}
}

// A deployment setting short tags must get the same canonical set the record
// and the embedded catalogs use; otherwise boot looks for locale/en.json.
func TestEnvSupportedLocalesCanonicalizesBareEnglish(t *testing.T) {
	t.Setenv("SUPPORTED_LOCALES", "en,pt-BR,pt-br,bad!")
	t.Setenv("DEFAULT_LOCALE", "en")
	c := &Config{}
	c.loadI18NEnv()
	if len(c.I18n.Supported) != 2 || c.I18n.Supported[0] != "en-US" || c.I18n.Supported[1] != "pt-BR" {
		t.Fatalf("Supported = %v, want [en-US pt-BR]", c.I18n.Supported)
	}
	if c.I18n.Default != "en-US" {
		t.Fatalf("Default = %q, want en-US", c.I18n.Default)
	}
}
