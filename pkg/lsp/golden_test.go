package lsp

import (
	"context"
	"os"
	"testing"

	"fastlsp/pkg/parser"
)

// mockIndexStoreForGolden is a local mock for golden tests.
type mockIndexStoreForGolden struct {
	symbols []parser.Symbol
	errDef  error
	errAny  error
}

func (m *mockIndexStoreForGolden) LookupDefinition(pkgPath, name string) (*parser.Symbol, error) {
	if m.errDef != nil {
		return nil, m.errDef
	}
	if len(m.symbols) == 0 {
		return nil, os.ErrNotExist
	}
	return &m.symbols[0], nil
}

func (m *mockIndexStoreForGolden) LookupSymbolAny(name string) ([]parser.Symbol, error) {
	if m.errAny != nil {
		return nil, m.errAny
	}
	return m.symbols, nil
}

// TestGolden_Definitions validates the full definition lookup chain:
//   - parse current file → find ident → resolve selector → query DB → return Location
func TestGolden_Definitions(t *testing.T) {
	mainURI := "file:///tmp/main.go"
	mainContent := `package main
import "test/pkg"
func main() { pkg.Hello() }
`
	helloSym := parser.Symbol{
		Name:     "Hello",
		Kind:     "func",
		FilePath: "/workspace/test/pkg/file1.go",
		Line:     2,
		Column:   1,
	}

	mockStore := &mockIndexStoreForGolden{
		symbols: []parser.Symbol{helloSym},
	}

	srv := NewServer(mockStore)
	srv.DidOpenTextDocument(DocumentURI(mainURI), mainContent)

	// Position of 'Hello' in line 3 (0-indexed): "func main() { pkg." = 15 chars
	params := TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: DocumentURI(mainURI)},
		Position:     Position{Line: 2, Character: 19},
	}

	locations, err := srv.HandleDefinition(context.Background(), &params)
	if err != nil {
		t.Fatalf("HandleDefinition error: %v", err)
	}
	if len(locations) == 0 {
		t.Fatal("expected at least one location, got none")
	}

	loc := locations[0]
	expectedURI := DocumentURI("file:///workspace/test/pkg/file1.go")
	if loc.URI != expectedURI {
		t.Errorf("URI mismatch: got %v, want %v", loc.URI, expectedURI)
	}
	if loc.Range.Start.Line != 1 {
		t.Errorf("Start.Line: got %d, want 1", loc.Range.Start.Line)
	}
	if loc.Range.Start.Character != 0 {
		t.Errorf("Start.Character: got %d, want 0", loc.Range.Start.Character)
	}
}

var _ = os.ErrNotExist