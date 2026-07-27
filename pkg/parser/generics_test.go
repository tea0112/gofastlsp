package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractSymbols_Generics(t *testing.T) {
	dir := t.TempDir()
	src := `package pkg

func Get[T any](v T) T { return v }
`
	p := filepath.Join(dir, "pkg.go")
	if err := os.WriteFile(p, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	syms, err := ExtractSymbols("pkg", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}

	if len(syms) != 1 {
		t.Fatalf("expected 1 symbol, got %d: %+v", len(syms), syms)
	}
	if syms[0].Name != "Get" {
		t.Errorf("expected name Get, got %s", syms[0].Name)
	}
	if syms[0].Signature == "" {
		t.Error("Signature should not be empty")
	}
	if !strings.Contains(syms[0].Signature, "T") {
		t.Errorf("expected signature to contain type parameter T, got %s", syms[0].Signature)
	}
}