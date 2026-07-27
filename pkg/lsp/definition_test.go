package lsp

import (
	"context"
	goast "go/ast"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"fastlsp/pkg/parser"
)

// ---------------------------------------------------------------------------
// Test fixtures
// ---------------------------------------------------------------------------

func newTestServer(store IndexStore) *Server {
	return &Server{indexStore: store, buffers: make(map[DocumentURI]string)}
}

// ---------------------------------------------------------------------------
// NewServer
// ---------------------------------------------------------------------------

func TestNewServer(t *testing.T) {
	mockStore := &mockIndexStore{}
	s := NewServer(mockStore)
	if s == nil {
		t.Fatal("NewServer returned nil")
	}
	if s.indexStore != mockStore {
		t.Error("indexStore not set correctly")
	}
	if s.buffers == nil {
		t.Error("buffers map not initialized")
	}
}

// ---------------------------------------------------------------------------
// File open/close
// ---------------------------------------------------------------------------

func TestDidOpenTextDocument(t *testing.T) {
	s := newTestServer(nil)
	s.DidOpenTextDocument("file:///a/b.go", "package p\n")
	if _, ok := s.buffers["file:///a/b.go"]; !ok {
		t.Error("file not stored in buffers")
	}
}

func TestDidCloseTextDocument(t *testing.T) {
	s := newTestServer(nil)
	s.DidOpenTextDocument("file:///a/b.go", "package p\n")
	s.DidCloseTextDocument("file:///a/b.go")
	if _, ok := s.buffers["file:///a/b.go"]; ok {
		t.Error("file still in buffers after close")
	}
}

// ---------------------------------------------------------------------------
// findLocalDefinition
// ---------------------------------------------------------------------------

func TestFindLocalDefinition_FuncParam(t *testing.T) {
	src := `package p
func F(x int) {}
`
	node, fset, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	var xIdent *goast.Ident
	for _, decl := range node.Decls {
		if fn, ok := decl.(*goast.FuncDecl); ok {
			for _, list := range fn.Type.Params.List {
				for _, n := range list.Names {
					if n.Name == "x" {
						xIdent = n
					}
				}
			}
		}
	}
	if xIdent == nil {
		t.Fatal("could not find x ident")
	}

	loc := findLocalDefinition(node, fset, xIdent)
	if loc == nil {
		t.Fatal("findLocalDefinition returned nil for func param")
	}
}

func TestFindLocalDefinition_TypeSpec(t *testing.T) {
	src := `package p
type MyType struct{}
`
	node, fset, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	var myType *goast.Ident
	for _, decl := range node.Decls {
		if gen, ok := decl.(*goast.GenDecl); ok {
			for _, spec := range gen.Specs {
				if ts, ok := spec.(*goast.TypeSpec); ok {
					myType = ts.Name
				}
			}
		}
	}
	if myType == nil {
		t.Fatal("could not find MyType ident")
	}

	loc := findLocalDefinition(node, fset, myType)
	if loc == nil {
		t.Fatal("findLocalDefinition returned nil for type spec")
	}
}

func TestFindLocalDefinition_ValueSpec(t *testing.T) {
	src := `package p
const MyConst = 1
var MyVar = 2
`
	node, fset, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	var myConst *goast.Ident
	for _, decl := range node.Decls {
		if gen, ok := decl.(*goast.GenDecl); ok {
			for _, spec := range gen.Specs {
				if vs, ok := spec.(*goast.ValueSpec); ok {
					for _, n := range vs.Names {
						if n.Name == "MyConst" {
							myConst = n
						}
					}
				}
			}
		}
	}
	if myConst == nil {
		t.Fatal("could not find MyConst ident")
	}

	loc := findLocalDefinition(node, fset, myConst)
	if loc == nil {
		t.Fatal("findLocalDefinition returned nil for const")
	}
	_ = myConst
}

func TestFindLocalDefinition_NotFound(t *testing.T) {
	src := `package p
const Defined = 1
`
	node, fset, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	nonExistent := &goast.Ident{Name: "NoSuch"}
	loc := findLocalDefinition(node, fset, nonExistent)
	if loc != nil {
		t.Error("expected nil for nonexistent identifier")
	}
}

// findLocalDefinition with a method that has a receiver and results.
func TestFindLocalDefinition_MethodWithReceiverAndResults(t *testing.T) {
	src := `package p
type T struct{}
func (t *T) Method(x int) string { return "" }
`
	node, fset, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	// Find "Method" ident in the FuncDecl.
	var methodIdent *goast.Ident
	for _, decl := range node.Decls {
		if fn, ok := decl.(*goast.FuncDecl); ok {
			if fn.Name.Name == "Method" {
				methodIdent = fn.Name
			}
		}
	}
	if methodIdent == nil {
		t.Fatal("could not find Method ident")
	}

	// When we search for "Method" (not a local def of a local var, just the method name itself),
	// findLocalDefinition won't find it since it searches for local vars/params, not the method declaration.
	// Instead test the parameter "x" which is on a method with receiver.
	var xIdent *goast.Ident
	for _, decl := range node.Decls {
		if fn, ok := decl.(*goast.FuncDecl); ok {
			if fn.Recv != nil && fn.Type.Params != nil {
				for _, list := range fn.Type.Params.List {
					for _, n := range list.Names {
						if n.Name == "x" {
							xIdent = n
						}
					}
				}
			}
		}
	}
	if xIdent == nil {
		t.Fatal("could not find x ident in method")
	}

	loc := findLocalDefinition(node, fset, xIdent)
	if loc == nil {
		t.Fatal("findLocalDefinition returned nil for method receiver param")
	}
}

// ---------------------------------------------------------------------------
// resolvePackageName
// ---------------------------------------------------------------------------

func TestResolvePackageName_StandardImport(t *testing.T) {
	src := `package p
import "fmt"
import "io"
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	result := resolvePackageName(node, &goast.Ident{Name: "fmt"})
	if result != "fmt" {
		t.Errorf("expected fmt, got %q", result)
	}
	result = resolvePackageName(node, &goast.Ident{Name: "io"})
	if result != "io" {
		t.Errorf("expected io, got %q", result)
	}
}

func TestResolvePackageName_Alias(t *testing.T) {
	src := `package p
import myio "io"
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	result := resolvePackageName(node, &goast.Ident{Name: "myio"})
	if result != "io" {
		t.Errorf("expected io (via myio alias), got %q", result)
	}
}

func TestResolvePackageName_NotAnImport(t *testing.T) {
	src := `package p
import "fmt"
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	result := resolvePackageName(node, &goast.Ident{Name: "NoExist"})
	if result != "" {
		t.Errorf("expected empty for nonexistent import, got %q", result)
	}
}

// ---------------------------------------------------------------------------
// findIdentAt
// ---------------------------------------------------------------------------

func TestFindIdentAt_HappyPath(t *testing.T) {
	src := `package p
func Exported() {}
`
	node, fset, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	tokFile := fset.File(node.Pos())
	lineStart := tokFile.LineStart(2)
	pos := lineStart + 8 // after "func "

	ident := findIdentAt(node, pos)
	if ident == nil {
		t.Fatal("findIdentAt returned nil")
	}
	if ident.Name != "Exported" {
		t.Errorf("expected Exported, got %s", ident.Name)
	}
}

func TestFindIdentAt_NoIdent(t *testing.T) {
	src := `package p
func F() {}
`
	node, fset, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	tokFile := fset.File(node.Pos())
	pos := tokFile.LineStart(2) + 13

	ident := findIdentAt(node, pos)
	if ident != nil {
		t.Errorf("expected nil for empty space, got %v", ident)
	}
}

// ---------------------------------------------------------------------------
// fileToURI
// ---------------------------------------------------------------------------

func TestFileToURI(t *testing.T) {
	uri := fileToURI("/tmp/foo/bar.go")
	expected := "file:///tmp/foo/bar.go"
	if uri != DocumentURI(expected) {
		t.Errorf("expected %q, got %q", expected, uri)
	}
}

// ---------------------------------------------------------------------------
// lastSegment
// ---------------------------------------------------------------------------

func TestLastSegment(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"fmt", "fmt"},
		{"io", "io"},
		{"golang.org/x/tools", "tools"},
		{"github.com/user/repo/pkg", "pkg"},
		{"", ""},
	}
	for _, c := range cases {
		got := lastSegment(c.in)
		if got != c.want {
			t.Errorf("lastSegment(%q): want %q, got %q", c.in, c.want, got)
		}
	}
}

// ---------------------------------------------------------------------------
// nodePath
// ---------------------------------------------------------------------------

func TestNodePath(t *testing.T) {
	src := `package p
import "fmt"
func F() { fmt.Println() }
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	// Find "Println" ident.
	var printlnIdent *goast.Ident
	goast.Inspect(node, func(n goast.Node) bool {
		if id, ok := n.(*goast.Ident); ok && id.Name == "Println" {
			printlnIdent = id
			return false
		}
		return true
	})
	if printlnIdent == nil {
		t.Fatal("could not find Println ident")
	}

	path, found := nodePath(node, printlnIdent)
	if !found {
		t.Fatal("nodePath did not find target")
	}
	if len(path) < 2 {
		t.Errorf("expected path of len >= 2, got %d", len(path))
	}
	// Verify the path contains both File and the ident.
	hasFile := false
	hasIdent := false
	for _, n := range path {
		if _, ok := n.(*goast.File); ok {
			hasFile = true
		}
		if n == printlnIdent {
			hasIdent = true
		}
	}
	if !hasFile {
		t.Error("path should contain *ast.File")
	}
	if !hasIdent {
		t.Error("path should contain Println ident")
	}
}

func TestNodePath_NotFound(t *testing.T) {
	src := `package p
func F() {}
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	// Create a synthetic ident not in the AST and search for it.
	phantom := &goast.Ident{Name: "Phantom"}
	// Phantom ident is not in the AST; nodePath should return (nil, false).
	path, found := nodePath(node, phantom)
	if found {
		t.Error("expected not found for phantom ident")
	}
	_ = path
}
// ---------------------------------------------------------------------------

// resolveSelector: ident is SelectorExpr.Sel (fmt.Println).
func TestResolveSelector_SelectorExpr(t *testing.T) {
	src := `package p
import "fmt"
func main() { fmt.Println() }
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	// Find "Println" ident.
	var printlnIdent *goast.Ident
	goast.Inspect(node, func(n goast.Node) bool {
		if id, ok := n.(*goast.Ident); ok && id.Name == "Println" {
			printlnIdent = id
			return false
		}
		return true
	})
	if printlnIdent == nil {
		t.Fatal("could not find Println ident")
	}

	pkgPath, symName := resolveSelector(node, printlnIdent)
	if pkgPath != "fmt" {
		t.Errorf("expected pkgPath=fmt, got %q", pkgPath)
	}
	if symName != "Println" {
		t.Errorf("expected symName=Println, got %q", symName)
	}
}

// resolveSelector: ident is not an import and not a selector Sel → returns ("", "").
func TestResolveSelector_NotAnImportOrSelector(t *testing.T) {
	src := `package p
const x = 1
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	// Find "x" ident.
	var xIdent *goast.Ident
	goast.Inspect(node, func(n goast.Node) bool {
		if id, ok := n.(*goast.Ident); ok && id.Name == "x" {
			xIdent = id
			return false
		}
		return true
	})
	if xIdent == nil {
		t.Fatal("could not find x ident")
	}

	pkgPath, symName := resolveSelector(node, xIdent)
	if pkgPath != "" {
		t.Errorf("expected empty pkgPath, got %q", pkgPath)
	}
	if symName != "" {
		t.Errorf("expected empty symName, got %q", symName)
	}
}

// resolveSelector: selector with X that is NOT an *ast.Ident (e.g., method call on result).
// This tests the sel.X type assertion failure path.
func TestResolveSelector_NonIdentX(t *testing.T) {
	src := `package p
import "bytes"
func f() { bytes.NewBuffer(nil).Write([]byte{}) }
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	// Find "Write" ident.
	var writeIdent *goast.Ident
	goast.Inspect(node, func(n goast.Node) bool {
		if id, ok := n.(*goast.Ident); ok && id.Name == "Write" {
			writeIdent = id
			return false
		}
		return true
	})
	if writeIdent == nil {
		t.Fatal("could not find Write ident")
	}

	// X of the selector is a CallExpr (not an Ident), so resolvePackageName
	// should return "" via the type assertion, and resolveSelector should return ("", "").
	pkgPath, symName := resolveSelector(node, writeIdent)
	if pkgPath != "" {
		t.Errorf("expected empty pkgPath for non-ident X, got %q", pkgPath)
	}
	if symName != "" {
		t.Errorf("expected empty symName, got %q", symName)
	}
}

// ---------------------------------------------------------------------------
// HandleDefinition integration
// ---------------------------------------------------------------------------

func TestHandleDefinition_ClosedFile(t *testing.T) {
	s := newTestServer(nil)
	_, err := s.HandleDefinition(context.Background(), &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: "file:///tmp/unopen.go"},
		Position:     Position{Line: 0, Character: 0},
	})
	if err != nil {
		t.Errorf("HandleDefinition on unopen file should not error, got: %v", err)
	}
}

func TestHandleDefinition_NotFound(t *testing.T) {
	mockStore := &mockIndexStore{errDef: os.ErrNotExist}
	s := newTestServer(mockStore)
	s.buffers["file:///tmp/f.go"] = `package p
import "fmt"
var _ = fmt.Println
`

	loc, err := s.HandleDefinition(context.Background(), &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: "file:///tmp/f.go"},
		Position:     Position{Line: 0, Character: 0},
	})
	if err != nil {
		t.Errorf("HandleDefinition should not error for not found: %v", err)
	}
	if loc != nil {
		t.Errorf("expected nil location for not found, got %+v", loc)
	}
}

func TestHandleDefinition_LocalTypeSpec(t *testing.T) {
	mockStore := &mockIndexStore{errDef: os.ErrNotExist}
	s := newTestServer(mockStore)
	fpath := filepath.Join(t.TempDir(), "local.go")
	content := `package main
type MyLocalType struct{}
`
	s.buffers[DocumentURI("file://"+fpath)] = content

	// "MyLocalType" starts at column 6 (0-indexed) on line 2.
	loc, err := s.HandleDefinition(context.Background(), &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: DocumentURI("file://" + fpath)},
		Position:     Position{Line: 1, Character: 6},
	})
	if err != nil {
		t.Fatalf("HandleDefinition error: %v", err)
	}
	if loc == nil || len(loc) == 0 {
		t.Fatal("expected a location for local type spec")
	}
}

func TestHandleDefinition_LocalFuncParam(t *testing.T) {
	mockStore := &mockIndexStore{errDef: os.ErrNotExist}
	s := newTestServer(mockStore)
	fpath := filepath.Join(t.TempDir(), "param.go")
	content := `package main
func F(x int) {}
`
	s.buffers[DocumentURI("file://"+fpath)] = content

	// "x" starts at column 7 (0-indexed) on line 2.
	loc, err := s.HandleDefinition(context.Background(), &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: DocumentURI("file://" + fpath)},
		Position:     Position{Line: 1, Character: 7},
	})
	if err != nil {
		t.Fatalf("HandleDefinition error: %v", err)
	}
	if loc == nil {
		t.Fatal("expected location for func param")
	}
}

func TestHandleDefinition_ImportedPackage(t *testing.T) {
	mockStore := &mockIndexStore{
		symbols: []parser.Symbol{
			{Name: "Println", Kind: "func", FilePath: "/go/pkg/mod/fmt/fmt.go", Line: 123, Column: 1},
		},
	}
	s := newTestServer(mockStore)
	s.buffers["file:///tmp/main.go"] = `package main
import "fmt"
func main() { fmt.Println() }
`

	// "Println" starts at column 18 (0-indexed) on line 3.
	loc, err := s.HandleDefinition(context.Background(), &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: "file:///tmp/main.go"},
		Position:     Position{Line: 2, Character: 18},
	})
	if err != nil {
		t.Fatalf("HandleDefinition error: %v", err)
	}
	if len(loc) == 0 {
		t.Fatal("expected at least one location")
	}
	if loc[0].URI != "file:///go/pkg/mod/fmt/fmt.go" {
		t.Errorf("wrong URI: %v", loc[0].URI)
	}
}

// LookupSymbolAny fallback: LookupDefinition returns error but LookupSymbolAny succeeds.
func TestHandleDefinition_LookupSymbolAnyFallback(t *testing.T) {
	mockStore := &mockIndexStore{
		symbols: []parser.Symbol{
			{Name: "Println", Kind: "func", FilePath: "/go/pkg/mod/fmt/fmt.go", Line: 200, Column: 5},
		},
		errDef: os.ErrNotExist, // LookupDefinition fails
	}
	s := newTestServer(mockStore)
	s.buffers["file:///tmp/main.go"] = `package main
import "fmt"
func main() { fmt.Println() }
`

	// "Println" at line 3, col 18. Should fall back to LookupSymbolAny.
	loc, err := s.HandleDefinition(context.Background(), &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: "file:///tmp/main.go"},
		Position:     Position{Line: 2, Character: 18},
	})
	if err != nil {
		t.Fatalf("HandleDefinition error: %v", err)
	}
	if len(loc) == 0 {
		t.Fatal("expected location via LookupSymbolAny fallback")
	}
}

// ---------------------------------------------------------------------------
// Mock index store
// ---------------------------------------------------------------------------

type mockIndexStore struct {
	symbols []parser.Symbol
	errDef error
	errAny error
}

func (m *mockIndexStore) LookupDefinition(pkgPath, name string) (*parser.Symbol, error) {
	if m.errDef != nil {
		return nil, m.errDef
	}
	if len(m.symbols) == 0 {
		return nil, os.ErrNotExist
	}
	return &m.symbols[0], nil
}

func (m *mockIndexStore) LookupSymbolAny(name string) ([]parser.Symbol, error) {
	if m.errAny != nil {
		return nil, m.errAny
	}
	return m.symbols, nil
}

// ---------------------------------------------------------------------------
// suppress unused warnings
// ---------------------------------------------------------------------------

var _ = token.NewFileSet
var _ = filepath.Join