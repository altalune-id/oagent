package boot

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sessionPkg = "altalune.id/oagent/internal/kernel/session"

// SECURITY: the system principal is built or recognized only by the stdio entry and the kernel seams that resolve it.
func TestSourceSystem_OnlyInAllowedFiles(t *testing.T) {
	root := filepath.Join("..", "..")
	allowedDirs := []string{
		filepath.Join(root, "internal", "kernel", "session"),
		filepath.Join(root, "internal", "kernel", "session", "sessiontest"),
		filepath.Join(root, "internal", "kernel", "authz"),
	}
	allowedFile := filepath.Join(root, "internal", "boot", "mcp_stdio.go")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if path == allowedFile || inAnyDir(path, allowedDirs) {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if refersToSystem(f, importName(f, sessionPkg)) {
			t.Errorf("%s refers to session.System or session.SourceSystem, or converts to session.Source; only the stdio entry and the kernel seams may", path)
		}
		return nil
	})
	require.NoError(t, err)
}

func TestRefersToSystem(t *testing.T) {
	for src, want := range map[string]bool{
		`package x; import "altalune.id/oagent/internal/kernel/session"; var _ = session.System`:                     true,
		`package x; import "altalune.id/oagent/internal/kernel/session"; var _ = session.SourceSystem`:               true,
		`package x; import "altalune.id/oagent/internal/kernel/session"; var _ = session.Source("system")`:           true,
		`package x; import s "altalune.id/oagent/internal/kernel/session"; var _ = s.Source(v)`:                      true,
		`package x; import "altalune.id/oagent/internal/kernel/session"; var _ = session.SourceAPIKey`:               false,
		`package x; import "altalune.id/oagent/internal/kernel/session"; var _ session.Source = session.SourceLocal`: false,
		`package x; var _ = session.System`: false,
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, parser.SkipObjectResolution)
		require.NoError(t, err, src)
		assert.Equal(t, want, refersToSystem(f, importName(f, sessionPkg)), src)
	}
}

func refersToSystem(f *ast.File, pkg string) bool {
	if pkg == "" {
		return false
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := n.X.(*ast.Ident); ok && id.Name == pkg && (n.Sel.Name == "System" || n.Sel.Name == "SourceSystem") {
				found = true
			}
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg && sel.Sel.Name == "Source" {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

func importName(f *ast.File, path string) string {
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, `"`) != path {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return filepath.Base(path)
	}
	return ""
}

func inAnyDir(path string, dirs []string) bool {
	for _, dir := range dirs {
		if filepath.Dir(path) == dir {
			return true
		}
	}
	return false
}
