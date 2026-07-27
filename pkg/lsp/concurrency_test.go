package lsp

import (
	"context"
	"os"
	"sync"
	"testing"

	"fastlsp/pkg/parser"
)

// ---------------------------------------------------------------------------
// Concurrent definition requests
// ---------------------------------------------------------------------------

// mockConcurrentStore returns nil locations and is safe for concurrent use.
type mockConcurrentStore struct {
	mu      sync.Mutex
	errDef  error
	errAny  error
}

func (m *mockConcurrentStore) LookupDefinition(pkgPath, name string) (*parser.Symbol, error) {
	if m.errDef != nil {
		return nil, m.errDef
	}
	return nil, os.ErrNotExist
}

func (m *mockConcurrentStore) LookupSymbolAny(name string) ([]parser.Symbol, error) {
	if m.errAny != nil {
		return nil, m.errAny
	}
	return nil, nil
}

// TestConcurrentDefinitionRequests fires 50 simultaneous HandleDefinition calls
// on the same open buffer and verifies none return an error.
func TestConcurrentDefinitionRequests(t *testing.T) {
	t.Parallel()

	mockStore := &mockConcurrentStore{}
	s := NewServer(mockStore)

	uri := DocumentURI("file:///tmp/concurrent.go")
	src := `package main

func Greet(name string) string { return "hi" }
`
	s.DidOpenTextDocument(uri, src)

	const goroutines = 50
	var wg sync.WaitGroup
	errCh := make(chan error, goroutines)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			params := &TextDocumentPositionParams{
				TextDocument: TextDocumentIdentifier{URI: uri},
					Position:     Position{Line: 2, Character: uint32(idx % 20)},
			}
			_, err := s.HandleDefinition(context.Background(), params)
			if err != nil {
				errCh <- err
			}
		}(i)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("HandleDefinition returned error: %v", err)
	}
}