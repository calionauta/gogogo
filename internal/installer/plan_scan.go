// Installer engine: tree-scanning helpers used by plan trims.
package installer

import (
	"errors"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	shapekit "github.com/calionauta/gogogo/internal/shape"
)

// sliceImporters lists the kept Go files that import the slice. It is the
// removal gate: deleting a package while something still imports it produces a
// tree that does not compile, and the proof build would only say so after the
// files are gone.
func sliceImporters(root, id string, skipPrefixes []string) ([]string, error) {
	if root == "" {
		return nil, nil
	}
	if _, statErr := os.Stat(filepath.Join(root, "go.mod")); statErr != nil {
		if errors.Is(statErr, fs.ErrNotExist) {
			// A directory the scaffold will clone: nothing here can import it yet.
			return nil, nil
		}
		return nil, statErr
	}
	mod, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	if mod == "" {
		return nil, nil
	}
	return targetImporters(root, mod+"/features/"+id, "features/"+id, skipPrefixes, nil)
}

func targetImporters(root, targetPkg, ownRelDir string, skipPrefixes, skipFiles []string) ([]string, error) {
	own := filepath.Join(root, filepath.FromSlash(ownRelDir)) + string(filepath.Separator)
	tree, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tree.Close() }()
	skipFileSet := make(map[string]bool, len(skipFiles))
	for _, sf := range skipFiles {
		skipFileSet[filepath.ToSlash(filepath.Clean(sf))] = true
	}
	var users []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if skippedScanDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if hasAnyPrefix(path, root, skipPrefixes) {
			return nil
		}
		rel, hit, ferr := fileImportsSlice(tree, root, path, own, targetPkg)
		if ferr != nil {
			return ferr
		}
		if hit && !skipFileSet[rel] {
			users = append(users, rel)
		}
		return nil
	})
	sort.Strings(users)
	return users, err
}

// removedPrefixes names the directories a shape will delete. The import scan
// runs on the tree BEFORE the shape is applied, so without this a `--shape web`
// tree would keep a slice only because cmd/gui — which the shape removes —
// imports it. Scanning what survives is the honest question.
func removedPrefixes(shapeName string) []string {
	cfg, err := shapekit.Parse(shapekit.Config{Shape: shapekit.Shape(shapeName)})
	if err != nil || cfg.Shape == shapekit.Full {
		return nil
	}
	keep := map[string]bool{}
	for _, ep := range cfg.Entrypoints {
		keep[ep] = true
	}
	var out []string
	for _, ep := range shapeEntrypoints {
		if !keep[ep] {
			out = append(out, ep)
		}
	}
	return out
}

// fileImportsSlice answers for one file: does it import the slice? It reads
// through the tree root, so a symlink cannot point the gate at a file the
// removal will not touch.
func fileImportsSlice(tree *os.Root, root, path, own, target string) (string, bool, error) {
	if !strings.HasSuffix(path, ".go") || strings.HasPrefix(path, own) {
		return "", false, nil
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", false, err
	}
	f, err := tree.Open(rel)
	if err != nil {
		return "", false, err
	}
	src, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		return "", false, err
	}
	// A generated file names its slice only until the generator runs again;
	// prune regenerates the registration itself, so its import is not a reason
	// to keep the slice.
	if generatedFile(src) {
		return "", false, nil
	}
	hit, err := importsSlice(rel, src, target)
	return filepath.ToSlash(rel), hit, err
}

// The directories a tree-scanning gate must not read. Named once because three
// gates (the import scan, the drift scan, the rename walk) skip the same noise.
const (
	dirNodeModules = "node_modules"
	dirData        = "data"
	dirSite        = "site"
	dirVendor      = "vendor"
	dirTmp         = "tmp"
)

// skippedScanDir is the noise a removal gate must not read: VCS data, installed
// packages, runtime data, generated site output, vendored code, scratch copies.
func skippedScanDir(name string) bool {
	switch name {
	case gitDirName, dirNodeModules, dirData, dirSite, dirVendor, dirTmp:
		return true
	}
	return false
}

// hasAnyPrefix reports whether path lives under one of the directories the
// shape is about to delete.
func hasAnyPrefix(path, root string, prefixes []string) bool {
	if len(prefixes) == 0 {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	for _, prefix := range prefixes {
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
			return true
		}
	}
	return false
}

// importsSlice reports whether one file imports the slice package or any of its
// subpackages.
func importsSlice(rel string, src []byte, target string) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), rel, src, parser.ImportsOnly)
	if err != nil {
		return false, err
	}
	for _, imp := range file.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if path == target || strings.HasPrefix(path, target+"/") {
			return true, nil
		}
	}
	return false, nil
}

// generatedHeaderBytes bounds the header scan: every generator in this tree
// writes its marker in the first lines.
const generatedHeaderBytes = 512

// generatedFile reports the "Code generated ... DO NOT EDIT." header. Those
// files are rewritten, not kept.
func generatedFile(src []byte) bool {
	if len(src) > generatedHeaderBytes {
		src = src[:generatedHeaderBytes]
	}
	text := string(src)
	return strings.Contains(text, "Code generated") && strings.Contains(text, "DO NOT EDIT")
}

// splitIDs is the comma list without the empty entries a trailing comma makes.
func splitIDs(selector string) []string {
	var out []string
	for id := range strings.SplitSeq(selector, ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// firstN caps an error message at the files that make the point.
func firstN(items []string, n int) []string {
	if len(items) <= n {
		return items
	}
	return items[:n]
}
