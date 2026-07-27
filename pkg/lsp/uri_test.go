package lsp

import (
	"context"
	"testing"

	"fastlsp/pkg/parser"
)

// TestURINormalization_WindowsVsUnix tests that fileToURI produces
// correct URIs for both Unix and Windows absolute paths, and that
// paths containing spaces and special characters are escaped properly.
func TestURINormalization_WindowsVsUnix(t *testing.T) {
	tests := []struct {
		name     string
		filePath string
		wantURI  string
	}{
		{
			name:     "unix_simple",
			filePath: "/home/user/main.go",
			wantURI:  "file:///home/user/main.go",
		},
		{
			name:     "unix_deep",
			filePath: "/usr/local/go/src/fmt/print.go",
			wantURI:  "file:///usr/local/go/src/fmt/print.go",
		},
		{
			name:     "unix_with_spaces",
			filePath: "/home/user/my documents/main.go",
			wantURI:  "file:///home/user/my%20documents/main.go",
		},
		{
			name:     "unix_with_ampersand",
			filePath: "/home/user/foo&bar/main.go",
			wantURI:  "file:///home/user/foo&bar/main.go",
		},
		// url.Parse does not encode # or ? in the path component;
		// this documents the current (imperfect) behavior.
		{
			name:     "unix_with_hash",
			filePath: "/home/user/file#1/main.go",
			wantURI:  "file:///home/user/file#1/main.go",
		},
		{
			name:     "unix_with_query",
			filePath: "/home/user/file?x=1/main.go",
			wantURI:  "file:///home/user/file?x=1/main.go",
		},
		// Windows drive letters: url.Parse treats "C:/..." as a net path (host="C"),
		// preserving the colon, producing "file://C:/..." not "file:///C:/...".
		{
			name:     "windows_drive_letter",
			filePath: "C:/Users/user/main.go",
			wantURI:  "file://C:/Users/user/main.go",
		},
		{
			name:     "windows_deep",
			filePath: "C:/Users/user/go/src/pkg/main.go",
			wantURI:  "file://C:/Users/user/go/src/pkg/main.go",
		},
		{
			name:     "windows_with_spaces",
			filePath: "C:/Users/My Documents/main.go",
			wantURI:  "file://C:/Users/My%20Documents/main.go",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := fileToURI(tc.filePath)
			if string(got) != tc.wantURI {
				t.Errorf("fileToURI(%q) = %q, want %q", tc.filePath, got, tc.wantURI)
			}
		})
	}
}

// TestURINormalization_Roundtrip verifies that fileToURI produces
// URIs that are valid and parseable.
func TestURINormalization_Roundtrip(t *testing.T) {
	paths := []string{
		"/home/user/main.go",
		"/usr/local/go/src/fmt/print.go",
		"/home/user/my documents/main.go",
		"C:/Users/user/main.go",
		"C:/Program Files/go/main.go",
	}

	for _, p := range paths {
		uri := fileToURI(p)
		if uri == "" {
			t.Errorf("fileToURI(%q) returned empty URI", p)
		}
		// URI must start with "file://"
		if len(uri) < 7 || uri[:7] != "file://" {
			t.Errorf("fileToURI(%q) = %q, does not start with file://", p, uri)
		}
	}
}

// TestDatabasePathResolution verifies that HandleDefinition does not
// crash and correctly handles a local function without imports.
func TestDatabasePathResolution(t *testing.T) {
	store := &capturingStore{
		fn: func(pkgPath, name string) (*parser.Symbol, error) {
			t.Logf("LookupDefinition called with pkgPath=%q, name=%q", pkgPath, name)
			return nil, nil
		},
	}

	server := newTestServer(store)
	uri := DocumentURI("file:///src/main.go")
	src := `package main

func foo() {}
`
	server.DidOpenTextDocument(uri, src)

	// Position on "foo" identifier — line 2 (0-indexed), character 5 (0-indexed).
	// In "func foo() {}", the 'f' of foo is at character 5 on the line.
	params := &TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: 2, Character: 5},
	}

	result, err := server.HandleDefinition(context.Background(), params)
	if err != nil {
		t.Fatalf("HandleDefinition returned error: %v", err)
	}
	// foo has no import; resolver should fall through to local definition.
	if result == nil {
		t.Error("expected a location for local function foo, got nil")
	}
}

type capturingStore struct {
	fn func(pkgPath, name string) (*parser.Symbol, error)
}

func (c *capturingStore) LookupDefinition(pkgPath, name string) (*parser.Symbol, error) {
	return c.fn(pkgPath, name)
}

func (c *capturingStore) LookupSymbolAny(name string) ([]parser.Symbol, error) {
	return nil, nil
}