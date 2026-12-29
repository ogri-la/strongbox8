package strongbox

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// users know nfo data as "metadata". an error may be shown in a dialog, so it never says
// "nfo". a message logged at INFO or above says "nfo (metadata)".
func Test_user_facing_wording(t *testing.T) {
	nfo_regex := regexp.MustCompile(`(?i)\bnfo\b`)
	path_list, err := filepath.Glob("*.go")
	assert.NoError(t, err)
	num_checked := 0
	for _, path := range path_list {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		assert.NoError(t, err)
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			msg, is_literal := call.Args[0].(*ast.BasicLit)
			if !is_literal {
				return true
			}
			name := "" // "slog.Warn", "warn_issue"
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				if pkg, is_ident := fn.X.(*ast.Ident); is_ident {
					name = pkg.Name + "." + fn.Sel.Name
				}
			}
			switch name {
			case "errors.New", "fmt.Errorf":
				num_checked++
				assert.False(t, nfo_regex.MatchString(msg.Value), "%s: say 'metadata': %s", fset.Position(node.Pos()), msg.Value)
			case "slog.Info", "slog.Warn", "slog.Error", "info_issue", "warn_issue":
				num_checked++
				rest := strings.ReplaceAll(msg.Value, "nfo (metadata)", "")
				assert.False(t, nfo_regex.MatchString(rest), "%s: say 'nfo (metadata)': %s", fset.Position(node.Pos()), msg.Value)
			}
			return true
		})
	}
	assert.Greater(t, num_checked, 100)
}
