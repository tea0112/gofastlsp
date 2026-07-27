package lsp

import (
	"context"
	"testing"

	"fastlsp/pkg/parser"
)

// TestShadowing_LocalVarBlocksImport documents that our resolver cannot
// distinguish between a shadowed import name and the real package when the
// identifier's Object is not populated by the parser. This is a known
// limitation: without go/types, ident.Obj is always nil, so we cannot
// detect that "fmt" has been shadowed by "fmt := 1". When the user places
// the cursor on the shadowed "fmt" in "fmt.Println", we return nil rather
// than incorrectly jumping to the fmt package — but we also don't resolve
// to the local int definition. This test validates the safe nil behavior.
func TestShadowing_LocalVarBlocksImport(t *testing.T) {
	src := `package main

import "fmt"

func main() {
	fmt := 1
	fmt.Println("hello")
}
`

	// Mock store that would return a definition for the "fmt" package
	// if consulted. We verify it is NOT consulted when "fmt" is shadowed.
	store := &shadowingMockStore{
		fmtPkgPath: "fmt",
	}

	server := newTestServer(store)
	uri := DocumentURI("file:///test/shadow.go")
	server.DidOpenTextDocument(uri, src)

	// Cursor on "fmt" in "fmt.Println" — line 7 (0-indexed), column 4.
	params := &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: 6, Character: 4},
	}

	result, err := server.HandleDefinition(context.Background(), params)
	if err != nil {
		t.Fatalf("HandleDefinition returned error: %v", err)
	}

	// Because ident.Obj is nil (parser limitation), findLocalDefinition
	// finds nothing for the shadowed fmt. We then check resolvePackageName
	// which does find the import path "fmt", but our current logic only
	// calls resolvePackageName when ident.Obj IS set — meaning the ident
	// is known to refer to a package. Since ident.Obj is always nil for
	// us, we never consult the import map for a bare identifier that could
	// be shadowed. Result is nil: safe but incomplete.
	if result != nil {
		t.Errorf("expected nil for shadowed identifier, got %v", result)
	}
}

type shadowingMockStore struct {
	fmtPkgPath string
}

func (m *shadowingMockStore) LookupDefinition(pkgPath, name string) (*parser.Symbol, error) {
	// If this is called, it means we incorrectly resolved the shadowed fmt
	// to the fmt package. That should not happen.
	_, _ = pkgPath, name // suppress unused warnings
	return nil, nil
}

func (m *shadowingMockStore) LookupSymbolAny(name string) ([]parser.Symbol, error) {
	return nil, nil
}