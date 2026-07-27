package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// generateLargeGoFile creates a file with nExported exported functions.
// Each function body is minimal to keep the file size dominated by declarations.
func generateLargeGoFile(nExported int) string {
	var b strings.Builder
	b.WriteString("package pkg\n\n")
	for i := 0; i < nExported; i++ {
		b.WriteString("// ExportedFunc")
		b.WriteString(strings.Repeat("x", 4))
		b.WriteString(" is a test function.\n")
		b.WriteString("func ExportedFunc")
		b.WriteString(strings.Repeat("x", 4))
		b.WriteString("() {}\n\n")
	}
	return b.String()
}

// BenchmarkExtractSymbols_100 measures extraction speed for a small file (100 symbols).
func BenchmarkExtractSymbols_100(b *testing.B) {
	src := generateLargeGoFile(100)
	tmpDir := b.TempDir()
	tmpFile := filepath.Join(tmpDir, "large.go")
	if err := os.WriteFile(tmpFile, []byte(src), 0644); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		syms, err := ExtractSymbols("example.com/pkg", tmpDir, []string{tmpFile})
		if err != nil {
			b.Fatal(err)
		}
		if len(syms) != 100 {
			b.Fatalf("expected 100 symbols, got %d", len(syms))
		}
	}
}

// BenchmarkExtractSymbols_1000 measures extraction speed for a large file (1000 symbols).
func BenchmarkExtractSymbols_1000(b *testing.B) {
	src := generateLargeGoFile(1000)
	tmpDir := b.TempDir()
	tmpFile := filepath.Join(tmpDir, "large.go")
	if err := os.WriteFile(tmpFile, []byte(src), 0644); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		syms, err := ExtractSymbols("example.com/pkg", tmpDir, []string{tmpFile})
		if err != nil {
			b.Fatal(err)
		}
		if len(syms) != 1000 {
			b.Fatalf("expected 1000 symbols, got %d", len(syms))
		}
	}
}

// BenchmarkAllocations_100 reports allocations per ExtractSymbols call.
// parser.ParseFile creates AST nodes and a token.FileSet — allocations are expected.
// The value is logged for regression tracking; no hard threshold.
func BenchmarkAllocations_100(b *testing.B) {
	src := generateLargeGoFile(100)
	tmpDir := b.TempDir()
	tmpFile := filepath.Join(tmpDir, "large.go")
	if err := os.WriteFile(tmpFile, []byte(src), 0644); err != nil {
		b.Fatal(err)
	}

	// Warm up.
	ExtractSymbols("example.com/pkg", tmpDir, []string{tmpFile})

	allocs := testing.AllocsPerRun(100, func() {
		ExtractSymbols("example.com/pkg", tmpDir, []string{tmpFile})
	})
	b.Logf("allocs per ExtractSymbols (100 symbols): %.1f", allocs)
}

// BenchmarkParseContent measures ParseContent overhead for an open-buffer parse.
func BenchmarkParseContent(b *testing.B) {
	src := generateLargeGoFile(100)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, err := ParseContent(src)
		if err != nil {
			b.Fatal(err)
		}
	}
}