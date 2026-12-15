// The languages a product ships, recorded once and read by everyone.
//
// WHY A FILE AND NOT ONLY AN ENV VAR. `SUPPORTED_LOCALES` answers the runtime
// question, but an operator's choice has to survive a new shell and travel with
// the tree: the CLI writes the record, the check compares recipes against it,
// and the boot reads it when the env var is unset. Env still wins, because a
// deployment must be able to override without editing a tracked file.
//
// WHY NOT `.gogogo/`. That directory is ignored on purpose (agent stamps and
// machine-local records). This is a product decision, so it is tracked and sits
// at the repo root where the operator can review it in a diff.
package projectlocales

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

// File is the tracked record, repo-relative.
const File = "locales.yml"

// recordMode is a tracked configuration file: readable, not executable.
const recordMode = 0o644

// Default is the set every tree starts with: the template's own example, with
// en-US as the default language (the first entry) and pt-BR beside it as the
// worked second catalog. A product that wants English only says so in its
// record and the set shrinks — Default is what answers a tree that has no
// record at all, and it has to keep the mechanism visible.
const defaultTag = "en-US"

var Default = []string{defaultTag, "pt-BR"}

// Record is the on-disk shape. One field, because a second list would be a
// second answer to the same question.
type Record struct {
	// Locales are the tags the product ships, in the order a picker shows them.
	// The first is the default the fallback resolves to.
	Locales []string `yaml:"locales"`
}

// Load reads the record at root. A missing file is not an error: it means the
// tree predates the record, and the caller falls back (env, then Default).
func Load(root string) (Record, bool, error) {
	raw, err := os.ReadFile(filepath.Join(root, File))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Record{}, false, nil
		}
		return Record{}, false, err
	}
	var rec Record
	if uerr := yaml.Unmarshal(raw, &rec); uerr != nil {
		return Record{}, false, fmt.Errorf("%s: %w", File, uerr)
	}
	tags, terr := Normalize(rec.Locales)
	if terr != nil {
		return Record{}, false, fmt.Errorf("%s: %w", File, terr)
	}
	rec.Locales = tags
	return rec, true, nil
}

// Write records the tags at root, normalized and validated, and seeds a core
// catalog for any tag the tree does not ship yet. The runtime embeds the whole
// locale directory and loads exactly the tags this record names, so the record
// and the catalog files are the single source; there is no hardcoded list to
// edit beside them.
func Write(root string, tags []string) (Record, error) {
	norm, err := Normalize(tags)
	if err != nil {
		return Record{}, err
	}
	rec := Record{Locales: norm}
	body, merr := yaml.Marshal(rec)
	if merr != nil {
		return Record{}, merr
	}
	header := "# The languages this product ships — read by the boot, the CLI and\n" +
		"# `make check-locales`. The first entry is the fallback.\n"
	path := filepath.Join(root, File)
	content := []byte(header + string(body))
	if werr := os.WriteFile(path, content, recordMode); werr != nil {
		return Record{}, werr
	}
	if serr := seedCatalogs(root, norm); serr != nil {
		return Record{}, serr
	}
	return rec, nil
}

// catalogDir is where the core catalogs live, one JSON file per tag. A tree
// without the localization plugin has no directory to seed and writes only the
// record.
const catalogDir = "internal/i18n/locale"

// seedCatalogs copies an existing catalog to any requested tag that has none,
// so a new language boots with a complete (English) fallback instead of a
// missing-file catalog error. Existing files are never overwritten: a
// translation is the operator's work.
func seedCatalogs(root string, tags []string) error {
	dir := filepath.Join(root, filepath.FromSlash(catalogDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var source string
	for _, name := range []string{defaultTag, "en"} {
		if _, serr := os.Stat(filepath.Join(dir, name+".json")); serr == nil {
			source = name + ".json"
			break
		}
	}
	if source == "" {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
				source = e.Name()
				break
			}
		}
	}
	if source == "" {
		return nil
	}
	raw, rerr := os.ReadFile(filepath.Join(dir, source))
	if rerr != nil {
		return rerr
	}
	for _, tag := range tags {
		dst := filepath.Join(dir, tag+".json")
		if _, serr := os.Stat(dst); serr == nil {
			continue
		}
		werr := os.WriteFile(dst, raw, recordMode) //nolint:gosec // tag is a validated BCP-47 tag inside catalogDir.
		if werr != nil {
			return werr
		}
	}
	return nil
}

// NormalizeTag canonicalizes one tag: a bare "en" becomes the full catalog tag
// defaultTag (x/text keeps "en" short, which would look for a file that does not
// exist), and any other tag takes x/text's canonical casing.
func NormalizeTag(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	parsed, err := language.Parse(trimmed)
	if err != nil || parsed.String() == "und" {
		return "", fmt.Errorf("invalid locale tag %q", raw)
	}
	tag := parsed.String()
	if tag == "en" {
		tag = defaultTag
	}
	return tag, nil
}

// Normalize trims, canonicalizes, de-duplicates and refuses an empty set. A
// bare "en" becomes defaultTag because the catalog is named after a full tag and
// the browser's en-US only matches that full tag; other tags keep their parsed
// form (casing is canonicalized by x/text/language).
func Normalize(tags []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, raw := range tags {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		tag, err := NormalizeTag(raw)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(tag)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tag)
	}
	if len(out) == 0 {
		return nil, errors.New("no locales: a product ships at least English")
	}
	// English is the floor. Any English tag satisfies it; "en" was already
	// canonicalized to en-US above so the catalog lookup matches.
	if !hasEnglish(out) {
		out = append([]string{defaultTag}, out...)
	}
	return out, nil
}

// Resolve answers the configured set for a tree: the record when present, then
// SUPPORTED_LOCALES, then Default. Precedence is documented, not inferred.
func Resolve(root, envRaw string) ([]string, string) {
	if rec, ok, err := Load(root); err == nil && ok {
		return rec.Locales, File
	}
	if tags, err := Normalize(splitCSV(envRaw)); err == nil && strings.TrimSpace(envRaw) != "" {
		return tags, "SUPPORTED_LOCALES"
	}
	return append([]string(nil), Default...), "default"
}

func splitCSV(raw string) []string {
	var out []string
	for tag := range strings.SplitSeq(raw, ",") {
		out = append(out, tag)
	}
	return out
}

// hasEnglish reports an English tag in any form ("en", "en-GB", defaultTag).
func hasEnglish(tags []string) bool {
	for _, t := range tags {
		base, _, _ := strings.Cut(strings.ToLower(t), "-")
		if base == "en" {
			return true
		}
	}
	return false
}
