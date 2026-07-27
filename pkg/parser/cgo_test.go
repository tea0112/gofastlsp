package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtractSymbols_CgoFile(t *testing.T) {
	dir := t.TempDir()
	src := `package cgopkg

// #include <stdlib.h>
import "C"

func Hello() { var x C.int = 1 }

func Exported() {}
`
	p := filepath.Join(dir, "cgopkg.go")
	if err := os.WriteFile(p, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := ExtractSymbols("cgopkg", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols must not error on CGO file: %v", err)
	}

	syms, err := ExtractSymbols("cgopkg", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}

	found := false
	for _, s := range syms {
		if s.Name == "Exported" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Exported not found in symbols")
	}
}