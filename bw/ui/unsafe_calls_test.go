package ui

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// returns each call to an `Unsafe*` function in the non-test Go files under `root`
// without an `unsafe:` comment on the line above, as "path:line".
func uncommented_unsafe_calls(t *testing.T, root string) []string {
	t.Helper()
	found := []string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			// tests in other packages create and remove directories while this walk runs.
			return nil
		}
		if err != nil {
			return err
		}
		if entry.IsDir() && path != root && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		// the text of the last comment line ending on each line
		comment_by_end_line := map[int]string{}
		for _, group := range file.Comments {
			last := group.List[len(group.List)-1]
			comment_by_end_line[fset.Position(group.End()).Line] = last.Text
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !strings.HasPrefix(sel.Sel.Name, "Unsafe") {
				return true
			}
			line := fset.Position(call.Pos()).Line
			if !strings.Contains(comment_by_end_line[line-1], "unsafe:") {
				found = append(found, fset.Position(call.Pos()).String())
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// each `Unsafe*` call in bw and strongbox evaluates a script as written.
// The comment above it says why the script holds no text from outside the program.
func TestUnsafeCallsAreCommented(t *testing.T) {
	for _, root := range []string{"..", filepath.Join("..", "..", "strongbox")} {
		for _, call := range uncommented_unsafe_calls(t, root) {
			t.Errorf("%s: `Unsafe*` call without an `unsafe:` comment on the line above saying why it is safe", call)
		}
	}
}
