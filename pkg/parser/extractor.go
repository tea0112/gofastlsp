// pkg/parser/extractor.go
// AST scanner that extracts only top-level exported symbol positions.
// Does NOT type-check — uses parser.ParseFile only for minimal CPU overhead.
package parser

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strings"
)

// Symbol represents an extracted top-level exported declaration.
type Symbol struct {
	PackagePath string
	Name        string
	Kind        string // "func", "type", "const", "var"
	FilePath    string
	Line        int
	Column      int
	Signature   string
}

// ExtractSymbols parses each file in a package and returns top-level exported symbols.
func ExtractSymbols(pkgPath, dir string, files []string) ([]Symbol, error) {
	fset := token.NewFileSet()
	var symbols []Symbol

	for _, filename := range files {
		if !strings.HasSuffix(filename, ".go") {
			continue
		}
		filePath := filename
		if !path.IsAbs(filename) {
			filePath = path.Join(dir, filename)
		}

		node, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
		if err != nil {
			continue
		}

		for _, decl := range node.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() {
					pos := fset.Position(d.Name.Pos())
					symbols = append(symbols, Symbol{
						PackagePath: pkgPath,
						Name:        d.Name.Name,
						Kind:        "func",
						FilePath:    filePath,
						Line:        pos.Line,
						Column:      pos.Column,
						Signature:   extractFuncSignature(d),
					})
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() {
							pos := fset.Position(s.Name.Pos())
							symbols = append(symbols, Symbol{
								PackagePath: pkgPath,
								Name:        s.Name.Name,
								Kind:        "type",
								FilePath:    filePath,
								Line:        pos.Line,
								Column:      pos.Column,
							})
						}
					case *ast.ValueSpec:
						kind := "const"
						if d.Tok == token.VAR {
							kind = "var"
						}
						for _, name := range s.Names {
							if name.IsExported() {
								pos := fset.Position(name.Pos())
								symbols = append(symbols, Symbol{
									PackagePath: pkgPath,
									Name:        name.Name,
									Kind:        kind,
									FilePath:    filePath,
									Line:        pos.Line,
									Column:      pos.Column,
								})
							}
						}
					}
				}
			}
		}
	}

	return symbols, nil
}

// extractFuncSignature reconstructs the function signature from AST tokens.
// Pure AST traversal — no go/types, no type-checking, minimal heap.
func extractFuncSignature(fn *ast.FuncDecl) string {
	var b strings.Builder
	b.WriteString("func ")

	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		b.WriteString("(")
		for i, field := range fn.Recv.List {
			if i > 0 {
				b.WriteString(", ")
			}
			for j, n := range field.Names {
				if j > 0 {
					b.WriteString(", ")
				}
				b.WriteString(n.Name)
			}
			b.WriteString(" ")
			b.WriteString(typeString(field.Type))
		}
		b.WriteString(") ")
	}

	b.WriteString(fn.Name.Name)
	b.WriteString("(")
	for i, field := range fn.Type.Params.List {
		if i > 0 {
			b.WriteString(", ")
		}
		for j, n := range field.Names {
			if j > 0 {
				b.WriteString(", ")
			}
			if n.Name != "" {
				b.WriteString(n.Name)
				b.WriteString(" ")
			}
			b.WriteString(typeString(field.Type))
		}
	}
	b.WriteString(")")
	if fn.Type.Results != nil && len(fn.Type.Results.List) > 0 {
		b.WriteString(" ")
		if len(fn.Type.Results.List) == 1 {
			b.WriteString(typeString(fn.Type.Results.List[0].Type))
		} else {
			b.WriteString("(")
			for i, field := range fn.Type.Results.List {
				if i > 0 {
					b.WriteString(", ")
				}
				if field.Names != nil && len(field.Names) > 0 && field.Names[0].Name != "" {
					b.WriteString(field.Names[0].Name)
					b.WriteString(" ")
				}
				b.WriteString(typeString(field.Type))
			}
			b.WriteString(")")
		}
	}
	return b.String()
}

// typeString returns a string representation of a type expression.
func typeString(e ast.Expr) string {
	switch expr := e.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.StarExpr:
		return "*" + typeString(expr.X)
	case *ast.SelectorExpr:
		return typeString(expr.X) + "." + expr.Sel.Name
	case *ast.ArrayType:
		if expr.Len == nil {
			return "[]" + typeString(expr.Elt)
		}
		return "[...]" + typeString(expr.Elt)
	case *ast.MapType:
		return "map[" + typeString(expr.Key) + "]" + typeString(expr.Value)
	case *ast.FuncType:
		return "func(...)"
	case *ast.InterfaceType:
		return "interface{}"
	case *ast.StructType:
		return "struct{}"
	case *ast.ChanType:
		return "chan " + typeString(expr.Value)
	case *ast.Ellipsis:
		return "..." + typeString(expr.Elt)
	default:
		return "any"
	}
}

// ParseContent parses Go source from a string (for open buffers in LSP).
func ParseContent(content string) (*ast.File, *token.FileSet, error) {
	fset := token.NewFileSet()
	if content == "" {
		// parser.ParseFile errors on empty input; return a minimal valid file.
		node, err := parser.ParseFile(fset, "buffer", strings.NewReader("package p"), 0)
		if err != nil {
			return nil, nil, err
		}
		return node, fset, nil
	}
	node, err := parser.ParseFile(fset, "buffer", strings.NewReader(content), parser.ParseComments)
	if err != nil {
		return nil, nil, err
	}
	return node, fset, nil
}

// FindIdentAt returns the *ast.Ident at the given line/col (1-indexed).
// Returns nil if line is out of range or the position contains no identifier.
func FindIdentAt(node *ast.File, fset *token.FileSet, line, col int) *ast.Ident {
	tokFile := fset.File(node.Pos())
	if tokFile == nil {
		return nil
	}
	// Bounds check: LineStart panics on line > file line count.
	if line < 1 || line > tokFile.LineCount() {
		return nil
	}
	lineStart := tokFile.LineStart(line)
	offset := lineStart + token.Pos(col)
	path, _ := pathEnclosing(node, offset)
	for _, n := range path {
		if id, ok := n.(*ast.Ident); ok {
			return id
		}
	}
	return nil
}

// pathEnclosing returns the path of nodes containing pos.
func pathEnclosing(node ast.Node, pos token.Pos) ([]ast.Node, bool) {
	var path []ast.Node
	var found bool
	ast.Inspect(node, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if n.Pos() <= pos && pos <= n.End() {
			path = append(path, n)
			if n == node {
				found = true
			}
			return true
		}
		return false
	})
	return path, found
}

// ResolvePackageName resolves an identifier to its import path.
// Returns "" for local definitions.
func ResolvePackageName(file *ast.File, ident *ast.Ident) string {
	if ident.Obj != nil {
		return "" // local definition
	}
	for _, imp := range file.Imports {
		alias := imp.Name
		pkgPath := strings.Trim(imp.Path.Value, `"`)
		if alias == nil {
			alias = &ast.Ident{Name: lastSegment(pkgPath)}
		}
		if alias.Name == ident.Name {
			return pkgPath
		}
	}
	return ""
}

func lastSegment(p string) string {
	idx := strings.LastIndex(p, "/")
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}