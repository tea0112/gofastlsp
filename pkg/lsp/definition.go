// pkg/lsp/definition.go
// LSP textDocument/definition handler using persistent SQLite index.
// No global type-checking — only the open file is parsed at any time.
package lsp

import (
	"context"
	"go/ast"
	stdparser "go/parser"
	"go/token"
	"net/url"
	"strings"

	"fastlsp/pkg/parser"
)

// IndexStore is the interface for symbol index lookups.
// Both *index.Store (production) and test mocks satisfy this interface.
type IndexStore interface {
	LookupDefinition(pkgPath, symbolName string) (*parser.Symbol, error)
	LookupSymbolAny(symbolName string) ([]parser.Symbol, error)
}

// DocumentURI is an LSP document URI.
type DocumentURI string

// Position is an LSP text position (0-indexed).
type Position struct {
	Line      uint32
	Character uint32
}

// Range is an LSP range.
type Range struct {
	Start Position
	End   Position
}

// Location is an LSP location.
type Location struct {
	URI   DocumentURI
	Range Range
}

// TextDocumentPositionParams is the LSP definition params.
type TextDocumentPositionParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
}

// TextDocumentIdentifier identifies a text document.
type TextDocumentIdentifier struct {
	URI DocumentURI `json:"uri"`
}

// Server is the LSP server state.
type Server struct {
	indexStore IndexStore
	buffers    map[DocumentURI]string
}

// NewServer creates a new LSP server with the given index store.
func NewServer(store IndexStore) *Server {
	return &Server{
		indexStore: store,
		buffers:    make(map[DocumentURI]string),
	}
}

// DidOpenTextDocument stores the open file content in memory.
func (s *Server) DidOpenTextDocument(uri DocumentURI, content string) {
	s.buffers[uri] = content
}

// DidCloseTextDocument removes the file from the open buffer cache.
func (s *Server) DidCloseTextDocument(uri DocumentURI) {
	delete(s.buffers, uri)
}

// HandleDidChange replaces the entire buffer content for a document.
// Used for full-document sync (LSP textDocument/didChange with nil Range).
func (s *Server) HandleDidChange(uri DocumentURI, content string) {
	s.buffers[uri] = content
}
// GetBuffer returns the cached content for a URI, or "" if not open.
func (s *Server) GetBuffer(uri DocumentURI) string {
	return s.buffers[uri]
}

// HandleDefinition processes a textDocument/definition request.
func (s *Server) HandleDefinition(ctx context.Context, params *TextDocumentPositionParams) ([]Location, error) {
	uri := params.TextDocument.URI
	content, ok := s.buffers[uri]
	if !ok {
		return nil, nil
	}

	node, fset, err := parser.ParseContent(content)
	if err != nil {
		return nil, nil
	}

	tokFile := fset.File(node.Pos())
	if tokFile == nil {
		return nil, nil
	}
	if int(params.Position.Line) >= tokFile.LineCount() {
		return nil, nil
	}

	lineStart := tokFile.LineStart(int(params.Position.Line) + 1)
	pos := lineStart + token.Pos(params.Position.Character)

	ident := findIdentAt(node, pos)
	if ident == nil {
		return nil, nil
	}

	// Try to resolve via imports (direct import name or selector expression).
	pkgPath, symName := resolveSelector(node, ident)
	if pkgPath != "" {
		sym, err := s.indexStore.LookupDefinition(pkgPath, symName)
		if err != nil {
			syms, err := s.indexStore.LookupSymbolAny(symName)
			if err != nil || len(syms) == 0 {
				return nil, nil
			}
			sym = &syms[0]
		}
		if sym == nil {
			return nil, nil
		}
		return []Location{{
			URI: fileToURI(sym.FilePath),
			Range: Range{
				Start: Position{Line: uint32(sym.Line - 1), Character: uint32(sym.Column - 1)},
				End:   Position{Line: uint32(sym.Line - 1), Character: uint32(sym.Column - 1 + len(sym.Name))},
			},
		}}, nil
	}

	// No import match — check local definitions in the current file.
	loc := findLocalDefinition(node, fset, ident)
	if loc != nil {
		return []Location{*loc}, nil
	}
	return nil, nil
}

// findIdentAt walks the AST to find the innermost *ast.Ident at a position.
func findIdentAt(node *ast.File, pos token.Pos) *ast.Ident {
	var result *ast.Ident
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if id.Pos() <= pos && pos <= id.End() {
				result = id
				return false
			}
		}
		return true
	})
	return result
}

// resolveSelector resolves an identifier that may be a direct import name
// or the Sel of a SelectorExpr (e.g. fmt.Println). Returns (pkgPath, symbolName).
// Returns ("", "") if the identifier is not resolveable via imports.
func resolveSelector(file *ast.File, ident *ast.Ident) (pkgPath, symName string) {
	// First: check if ident is a direct import alias.
	if path := resolvePackageName(file, ident); path != "" {
		return path, ident.Name
	}

	// Second: check if ident is the Sel of a SelectorExpr.
	// Walk parent chain to find if ident is the Sel of a SelectorExpr.
	path, _ := nodePath(file, ident)
	for i := len(path) - 1; i >= 0; i-- {
		if sel, ok := path[i].(*ast.SelectorExpr); ok {
			if sel.Sel == ident {
				// ident is the field of the selector; resolve X to a package.
				if id, ok := sel.X.(*ast.Ident); ok {
					if importPath := resolvePackageName(file, id); importPath != "" {
						return importPath, ident.Name
					}
				}
			}
		}
	}

	return "", ""
}

// resolvePackageName maps an identifier to its import path.
// Returns "" if it's not found in the import map.
func resolvePackageName(file *ast.File, ident *ast.Ident) string {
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

// findLocalDefinition searches the current file for a local definition matching ident.Name.
func findLocalDefinition(file *ast.File, fset *token.FileSet, ident *ast.Ident) *Location {
	tokFile := fset.File(file.Pos())
	filePath := "buffer"
	if tokFile != nil {
		filePath = tokFile.Name()
	}

	for _, decl := range file.Decls {
		switch fn := decl.(type) {
		case *ast.FuncDecl:
			// Check if the identifier matches the function's own name.
			if fn.Name.Name == ident.Name {
				p := fset.Position(fn.Name.Pos())
				return &Location{
					URI: fileToURI(filePath),
					Range: Range{
						Start: Position{Line: uint32(p.Line - 1), Character: uint32(p.Column - 1)},
						End:   Position{Line: uint32(p.Line - 1), Character: uint32(p.Column - 1 + len(fn.Name.Name))},
					},
				}
			}
			// Build field-lists slice; nil checks required because
			// fn.Recv and fn.Type.Results can both be nil (no receiver / no return values).
			lists := [][]*ast.Field{fn.Type.Params.List}
			if fn.Recv != nil {
				lists = append(lists, fn.Recv.List)
			}
			if fn.Type.Results != nil {
				lists = append(lists, fn.Type.Results.List)
			}
			for _, list := range lists {
				for _, field := range list {
					for _, n := range field.Names {
						if n.Name == ident.Name {
							p := fset.Position(n.Pos())
							return &Location{
								URI: fileToURI(filePath),
								Range: Range{
									Start: Position{Line: uint32(p.Line - 1), Character: uint32(p.Column - 1)},
									End:   Position{Line: uint32(p.Line - 1), Character: uint32(p.Column - 1 + len(n.Name))},
								},
							}
						}
					}
				}
			}
		case *ast.GenDecl:
			if loc := searchGenDecl(fn, ident.Name, fset, filePath); loc != nil {
				return loc
			}
		}
	}
	return nil
}

func searchGenDecl(decl *ast.GenDecl, name string, fset *token.FileSet, filePath string) *Location {
	for _, spec := range decl.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if s.Name.Name == name {
				p := fset.Position(s.Name.Pos())
				return &Location{
					URI: fileToURI(filePath),
					Range: Range{
						Start: Position{Line: uint32(p.Line - 1), Character: uint32(p.Column - 1)},
						End:   Position{Line: uint32(p.Line - 1), Character: uint32(p.Column - 1 + len(s.Name.Name))},
					},
				}
			}
		case *ast.ValueSpec:
			for _, n := range s.Names {
				if n.Name == name {
					p := fset.Position(n.Pos())
					return &Location{
						URI: fileToURI(filePath),
						Range: Range{
							Start: Position{Line: uint32(p.Line - 1), Character: uint32(p.Column - 1)},
							End:   Position{Line: uint32(p.Line - 1), Character: uint32(p.Column - 1 + len(n.Name))},
						},
					}
				}
			}
		}
	}
	return nil
}

// nodePath returns the path of nodes from root to target (inclusive).
func nodePath(root, target ast.Node) ([]ast.Node, bool) {
	var path []ast.Node
	var found bool
	var search func(n ast.Node)
	search = func(n ast.Node) {
		if n == nil || found {
			return
		}
		path = append(path, n)
		if n == target {
			found = true
			return
		}
		for _, c := range astChildren(n) {
			search(c)
			if found {
				return
			}
		}
		path = path[:len(path)-1]
	}
	search(root)
	return path, found
}

// astChildren returns the direct children of n (excluding n itself).
func astChildren(n ast.Node) []ast.Node {
	if n == nil {
		return nil
	}
	var kids []ast.Node
	ast.Inspect(n, func(sub ast.Node) bool {
		if sub != nil && sub != n {
			kids = append(kids, sub)
		}
		return true
	})
	return kids
}

// fileToURI converts an absolute file path to a file:// URI.
func fileToURI(filePath string) DocumentURI {
	u, _ := url.Parse("file://" + filePath)
	return DocumentURI(u.String())
}

func lastSegment(p string) string {
	idx := strings.LastIndex(p, "/")
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}

// keep stdlib parser referenced
var _ = stdparser.ParseFile