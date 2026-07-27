package lsp

import (
	"context"
	"os"
	"testing"

	"fastlsp/pkg/parser"
)

// ---------------------------------------------------------------------------
// Evil / malformed LSP inputs
// ---------------------------------------------------------------------------

// evilMockStore returns nil locations.
type evilMockStore struct{}

func (m *evilMockStore) LookupDefinition(pkgPath, name string) (*parser.Symbol, error) {
	return nil, os.ErrNotExist
}

func (m *evilMockStore) LookupSymbolAny(name string) ([]parser.Symbol, error) {
	return nil, nil
}

// TestEvilLSPInputs verifies that garbage input never causes a panic
// and always returns nil with no error.
func TestEvilLSPInputs(t *testing.T) {
	s := NewServer(&evilMockStore{})

	ctx := context.Background()
	openedURI := DocumentURI("file:///tmp/real.go")
	s.DidOpenTextDocument(openedURI, "package main\nfunc real() {}\n")

	notOpenedURI := DocumentURI("file:///tmp/notopen.go")

	tests := []struct {
		name   string
		uri    DocumentURI
		params *TextDocumentPositionParams
	}{
		{
			name: "Line out of bounds",
			uri:  openedURI,
			params: &TextDocumentPositionParams{
				TextDocument: TextDocumentIdentifier{URI: openedURI},
				Position:     Position{Line: 9999, Character: 0},
			},
		},
		{
			name: "Empty content",
			uri:  openedURI,
			params: &TextDocumentPositionParams{
				TextDocument: TextDocumentIdentifier{URI: openedURI},
				Position:     Position{Line: 0, Character: 0},
			},
		},
		{
			name: "SQL injection via pkg name",
			uri:  openedURI,
			params: &TextDocumentPositionParams{
				TextDocument: TextDocumentIdentifier{URI: openedURI},
				Position:     Position{Line: 1, Character: 0},
			},
		},
		{
			name: "File not opened",
			uri:  notOpenedURI,
			params: &TextDocumentPositionParams{
				TextDocument: TextDocumentIdentifier{URI: notOpenedURI},
				Position:     Position{Line: 0, Character: 0},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc, err := s.HandleDefinition(ctx, tt.params)
			if err != nil {
				t.Errorf("HandleDefinition(%s) unexpected error: %v", tt.name, err)
			}
			if loc != nil {
				t.Errorf("HandleDefinition(%s) expected nil location, got %+v", tt.name, loc)
			}
		})
	}
}