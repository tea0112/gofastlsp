package lsp

import (
	"context"
	"testing"

	"fastlsp/pkg/parser"
)

// mockFullSyncStore returns nil for all lookups.
type mockFullSyncStore struct{}

func (m *mockFullSyncStore) LookupDefinition(pkgPath, name string) (*parser.Symbol, error) {
	return nil, nil
}

func (m *mockFullSyncStore) LookupSymbolAny(name string) ([]parser.Symbol, error) {
	return nil, nil
}

// TestDidChange_FullDocumentSync verifies that HandleDidChange replaces
// the entire buffer content. After replacement, symbols from the old
// content are unreachable and symbols from the new content are accessible.
func TestDidChange_FullDocumentSync(t *testing.T) {
	srv := NewServer(&mockFullSyncStore{})
	uri := DocumentURI("file:///src/main.go")

	// Open a file with two exported functions.
	src := `package main

func foo() {}
func bar() {}
`
	srv.DidOpenTextDocument(uri, src)

	// HandleDidChange replaces the buffer — only foo remains.
	newSrc := `package main

func foo() {}
`
	srv.HandleDidChange(uri, newSrc)

	// Verify buffer content was replaced using GetBuffer.
	if got := srv.GetBuffer(uri); got != newSrc {
		t.Errorf("buffer mismatch after HandleDidChange\ngot:  %q\nwant: %q", got, newSrc)
	}

	// "bar" no longer exists in the file — querying should return nil (no error).
	paramsBar := &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: 3, Character: 5}, // would be "bar" if file unchanged
	}
	result, err := srv.HandleDefinition(context.Background(), paramsBar)
	if err != nil {
		t.Fatalf("HandleDefinition(bar) after DidChange returned error: %v", err)
	}
	if result != nil {
		t.Errorf("expected nil for deleted symbol bar, got %v", result)
	}

	// "foo" should still be found via findLocalDefinition.
	paramsFoo := &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: 2, Character: 5}, // "foo" func declaration
	}
	result, err = srv.HandleDefinition(context.Background(), paramsFoo)
	if err != nil {
		t.Fatalf("HandleDefinition(foo) after DidChange returned error: %v", err)
	}
	if result == nil {
		t.Error("expected to find foo after DidChange, got nil")
	}
}
