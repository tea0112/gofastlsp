package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func FuzzExtractSymbols(f *testing.F) {
	f.Add([]byte("package pkg\nfunc Hello() {}"))
	f.Add([]byte("package main\nimport \"fmt\"\nfunc main() { fmt.Println(1) }"))
	f.Add([]byte("package pkg\ntype T struct { Field int }"))

	f.Fuzz(func(t *testing.T, src []byte) {
		dir := t.TempDir()
		name := filepath.Join(dir, "fuzz.go")
		if err := os.WriteFile(name, src, 0644); err != nil {
			t.Skip()
		}

		syms, err := ExtractSymbols("", dir, []string{name})
		if err != nil {
			t.Skip()
		}

		for _, sym := range syms {
			if sym.Name == "" {
				t.Errorf("symbol name is empty")
			}
			if sym.Line < 1 {
				t.Errorf("symbol line is %d, want >= 1", sym.Line)
			}
		}
	})
}