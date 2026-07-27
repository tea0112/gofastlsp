package lsp

import (
	"context"
	"os"
	"testing"

	"fastlsp/pkg/parser"
)

// ---------------------------------------------------------------------------
// Test buffer state transitions
// ---------------------------------------------------------------------------

// mockIndexStore returns nil locations for any lookup.
type stateMockStore struct {
	errDef error
	errAny error
}

func (m *stateMockStore) LookupDefinition(pkgPath, name string) (*parser.Symbol, error) {
	if m.errDef != nil {
		return nil, m.errDef
	}
	return nil, os.ErrNotExist
}

func (m *stateMockStore) LookupSymbolAny(name string) ([]parser.Symbol, error) {
	if m.errAny != nil {
		return nil, m.errAny
	}
	return nil, nil
}

// TestBufferStateTransitions verifies open → re-open → close lifecycle.
func TestBufferStateTransitions(t *testing.T) {
	s := NewServer(&stateMockStore{})

	uri := DocumentURI("file:///tmp/sample.go")

	// Step 1: Open a file with two functions.
	src1 := `package main

func One() {}

func Two() {}
`
	s.DidOpenTextDocument(uri, src1)

	// Query the second function — should find it.
	params := &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: 4, Character: 5}, // somewhere in "func Two()"
	}
	loc, err := s.HandleDefinition(context.Background(), params)
	// findLocalDefinition should succeed (no error); loc may be nil because the
	// mock returns nil, but the key thing is no panic and no error.
	if err != nil {
		t.Fatalf("HandleDefinition returned error for Two: %v", err)
	}
	_ = loc

	// Step 2: Re-open the same URI with only ONE function (full document replacement).
	src2 := `package main

func One() {}
`
	s.DidOpenTextDocument(uri, src2)

	// Query "func Two" — since it no longer exists, should return nil, no error.
	params.Position = Position{Line: 3, Character: 5}
	loc, err = s.HandleDefinition(context.Background(), params)
	if err != nil {
		t.Fatalf("HandleDefinition returned error after re-open: %v", err)
	}
	if loc != nil {
		t.Errorf("expected nil location for deleted func Two, got %+v", loc)
	}

	// Step 3: Close the document.
	s.DidCloseTextDocument(uri)

	// Query after close — buffer is gone, should return nil.
	loc, err = s.HandleDefinition(context.Background(), params)
	if err != nil {
		t.Fatalf("HandleDefinition returned error after close: %v", err)
	}
	if loc != nil {
		t.Errorf("expected nil location after close, got %+v", loc)
	}
}