// Installer engine: the paths a rename moves (cmd/<name>, skills/<name>, symlinks).
package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	shapekit "github.com/calionauta/gogogo/internal/shape"
)

// moveRenamePaths moves every path whose NAME carries the template name:
// cmd/gogogo, cmd/gogogo-mcp and skills/gogogo-coding-standards. Only the
// shallowest such prefix moves, so a directory moves once instead of each file
// inside it and nothing is moved into itself.
func moveRenamePaths(t *treeFS, root, oldName, newName string) error {
	moves, err := renamePathMoves(root, oldName, newName)
	if err != nil {
		return err
	}
	for _, m := range moves {
		oldAbs := filepath.Join(root, filepath.FromSlash(m[0]))
		newAbs := filepath.Join(root, filepath.FromSlash(m[1]))
		if err := t.Rename(oldAbs, newAbs); err != nil {
			return fmt.Errorf("move %s to %s: %w", m[0], m[1], err)
		}
	}
	return nil
}

func renamePathMoves(root, oldName, newName string) ([][2]string, error) {
	prefixes := map[string]struct{}{}
	if err := walkRenameTree(root, func(rel string, _ os.FileInfo) error {
		if isEvolutionPath(rel) {
			return nil
		}
		parts := strings.Split(rel, "/")
		for i, part := range parts {
			// A name-bearing path moves with the project. The consumer MCP is
			// the exception: its directory is a PLACEHOLDER (`product-mcp`), and
			// it must become the product's own name — two products on one PATH
			// cannot both install `product-mcp`.
			// The consumer CLI takes the bare name, the MCP keeps the suffix.
			// `product-cli` is checked before the MCP placeholder because the
			// two share the `product` prefix and a later pass would see
			// `product-cli` as a name-bearing path once it had been rewritten.
			if part == shapekit.CmdProductCLIBase {
				prefixes[strings.Join(parts[:i+1], "/")] = struct{}{}
				break
			}
			if part == shapekit.CmdProductMCPBase {
				prefixes[strings.Join(parts[:i+1], "/")] = struct{}{}
				break
			}
			if strings.Contains(part, oldName) {
				prefixes[strings.Join(parts[:i+1], "/")] = struct{}{}
				break
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	ordered := make([]string, 0, len(prefixes))
	for prefix := range prefixes {
		ordered = append(ordered, prefix)
	}
	slices.Sort(ordered)

	moves := make([][2]string, 0, len(ordered))
	for _, old := range ordered {
		nested := false
		for _, other := range ordered {
			if other != old && strings.HasPrefix(old, other+"/") {
				nested = true
				break
			}
		}
		if nested {
			continue
		}
		moves = append(moves, [2]string{old, renameTargetPath(old, oldName, newName)})
	}
	return moves, nil
}

// isEvolutionPath reports whether rel is the evolution builder or its MCP and
// therefore keeps its name across the rename.
func isEvolutionPath(rel string) bool {
	rel = strings.TrimSuffix(rel, "/")
	for _, ep := range evolutionEntrypoints {
		if rel == ep || strings.HasPrefix(rel, ep+"/") {
			return true
		}
	}
	return false
}

// renameTargetPath is the new path for one move. A name-bearing path swaps the
// project name; the consumer MCP's placeholder segment becomes the product's
// name instead, because `product-mcp` contains nothing to substitute.
func renameTargetPath(old, oldName, newName string) string {
	if strings.HasSuffix(old, "/"+shapekit.CmdProductMCPBase) ||
		old == shapekit.CmdProductMCPBase {
		return strings.TrimSuffix(old, shapekit.CmdProductMCPBase) + newName + "-mcp"
	}
	// The consumer CLI takes the BARE name: `cmd/product-cli` -> `cmd/<product>`.
	// The evolution pair keeps its own `cmd/gogogo` paths (see isEvolutionPath).
	if strings.HasSuffix(old, "/"+shapekit.CmdProductCLIBase) ||
		old == shapekit.CmdProductCLIBase {
		return strings.TrimSuffix(old, shapekit.CmdProductCLIBase) + newName
	}
	return strings.ReplaceAll(old, oldName, newName)
}

// repointRenameSymlinks rewrites a symlink's TARGET, which no content pass can
// see: `.agents/skills/<name>` is a tracked entry whose "content" is the target
// string. Moving the skill directory without this leaves the registration
// dangling and the skill silently invisible to an agent host.
func repointRenameSymlinks(t *treeFS, root, oldName, newName string) error {
	return walkRenameTree(root, func(rel string, info os.FileInfo) error {
		if info.Mode()&os.ModeSymlink == 0 {
			return nil
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		target, err := t.Readlink(abs)
		if err != nil {
			return fmt.Errorf("read link %s: %w", rel, err)
		}
		fixed := strings.ReplaceAll(target, oldName, newName)
		if fixed == target {
			return nil
		}
		if err := t.Symlink(fixed, abs); err != nil {
			return fmt.Errorf("repoint %s: %w", rel, err)
		}
		return nil
	})
}

// walkRenameTree visits every entry under root - files, directories and
// symlinks - skipping .git. Slash-separated relative paths keep the comparison
// with the rename rules (written for git) the same on every platform. Walk does
// not follow symlinks, so a link is reported as a link, never as its target.
// isVendoredSkill reports whether a slash-separated repo-relative path names
// a vendored upstream skill (skills/daisyui/, skills/stelow-workflow-
// coding-standards/). Both are byte-identical pins (UPSTREAM_SHA) refreshed
// by script: only skills/gogogo-coding-standards carries the project name,
// so only it moves or rewrites on a rename.
func isVendoredSkill(rel string) bool {
	return rel == "skills/daisyui" ||
		strings.HasPrefix(rel, "skills/daisyui/") ||
		strings.HasPrefix(rel, "skills/stelow-workflow-coding-standards")
}
