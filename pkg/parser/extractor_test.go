package parser

import (
	"go/ast"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractSymbols_HappyPath(t *testing.T) {
	dir := t.TempDir()
	src := `
package foo

// Bar is a test function.
func Bar(s string) error { return nil }

// Baz is an exported type.
type Baz struct{}

// Qux is an exported constant.
const Qux = 42

// quux is private — must not appear.
func quux() {}
`
	p := filepath.Join(dir, "foo.go")
	if err := os.WriteFile(p, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	syms, err := ExtractSymbols("example.com/foo", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}

	if len(syms) != 3 {
		t.Fatalf("expected 3 symbols, got %d: %+v", len(syms), syms)
	}
	nameMap := make(map[string]bool)
	for _, s := range syms {
		nameMap[s.Name] = true
	}
	if !nameMap["Bar"] {
		t.Error("Bar not found")
	}
	if !nameMap["Baz"] {
		t.Error("Baz not found")
	}
	if !nameMap["Qux"] {
		t.Error("Qux not found")
	}
	if nameMap["quux"] {
		t.Error("quux (unexported) should not be present")
	}
	for _, s := range syms {
		if s.PackagePath != "example.com/foo" {
			t.Errorf("wrong package path: %s", s.PackagePath)
		}
		if s.FilePath != p {
			t.Errorf("wrong file path: %s", s.FilePath)
		}
		if s.Line == 0 || s.Column == 0 {
			t.Errorf("zero line/col for %s", s.Name)
		}
	}
}

func TestExtractSymbols_BrokenFile(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.go")
	os.WriteFile(broken, []byte("package p\nfunc f() { {"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{broken})
	if err != nil {
		t.Fatalf("ExtractSymbols should not error on broken file: %v", err)
	}
	if len(syms) != 0 {
		t.Errorf("expected 0 symbols for broken file, got %d", len(syms))
	}
}

func TestExtractSymbols_BothFilesReturned(t *testing.T) {
	// ExtractSymbols does NOT filter _test.go — that's the caller's job.
	// Verify it returns symbols from both normal and test files.
	dir := t.TempDir()
	normal := filepath.Join(dir, "normal.go")
	xtest := filepath.Join(dir, "normal_test.go")
	for _, f := range []string{normal, xtest} {
		os.WriteFile(f, []byte("package p\nfunc Exported() {}"), 0644)
	}

	syms, err := ExtractSymbols("example.com/p", dir, []string{normal, xtest})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	if len(syms) != 2 {
		t.Errorf("expected 2 symbols (no internal filtering), got %d", len(syms))
	}
}

func TestExtractSymbols_OnlyExported(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.go")
	// All lowercase = unexported → ExtractSymbols should return 0
	os.WriteFile(p, []byte("package p\nfunc privateFunc() {}\nfunc privateFunc2() {}\nconst privateConst = 1\ntype privateType struct{}\n"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	if len(syms) != 0 {
		t.Errorf("expected 0 exported symbols (all private), got %d", len(syms))
	}
}

func TestExtractSymbols_FuncKind(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.go")
	os.WriteFile(p, []byte("package p\nfunc Exported(a int, b string) (int, error) { return 0, nil }\n"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	if len(syms) != 1 {
		t.Fatalf("expected 1 symbol, got %d", len(syms))
	}
	if syms[0].Kind != "func" {
		t.Errorf("expected kind=func, got %s", syms[0].Kind)
	}
	if syms[0].Signature == "" {
		t.Error("signature should be non-empty for func")
	}
}

func TestExtractSymbols_ConstVarKind(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.go")
	os.WriteFile(p, []byte("package p\nvar ExportedVar = 1\nconst ExportedConst = 2\n"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	kinds := make(map[string]string)
	for _, s := range syms {
		kinds[s.Name] = s.Kind
	}
	if kinds["ExportedVar"] != "var" {
		t.Errorf("ExportedVar kind: expected var, got %s", kinds["ExportedVar"])
	}
	if kinds["ExportedConst"] != "const" {
		t.Errorf("ExportedConst kind: expected const, got %s", kinds["ExportedConst"])
	}
}

func TestExtractSymbols_ReceiverMethod(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.go")
	os.WriteFile(p, []byte("package p\ntype T struct{}\nfunc (t *T) Method() {}\n"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	found := false
	for _, s := range syms {
		if s.Name == "Method" && s.Kind == "func" {
			found = true
		}
	}
	if !found {
		t.Error("Method with receiver not found")
	}
}

func TestExtractSymbols_TypeSignature(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.go")
	os.WriteFile(p, []byte("package p\ntype MyType struct{}\n"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	if len(syms) != 1 {
		t.Fatalf("expected 1 symbol, got %d", len(syms))
	}
	if syms[0].Kind != "type" {
		t.Errorf("kind: expected type, got %s", syms[0].Kind)
	}
}

func TestExtractSymbols_MultipleFiles(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.go")
	f2 := filepath.Join(dir, "b.go")
	os.WriteFile(f1, []byte("package p\nfunc A() {}\n"), 0644)
	os.WriteFile(f2, []byte("package p\nfunc B() {}\n"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{f1, f2})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	if len(syms) != 2 {
		t.Errorf("expected 2 symbols, got %d", len(syms))
	}
}

func TestExtractSymbols_UnexportedIgnored(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.go")
	os.WriteFile(p, []byte("package p\nfunc foo() {}\ntype bar struct{}\nconst baz = 1\nvar qux = 2\n"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	if len(syms) != 0 {
		t.Errorf("expected 0 for all unexported, got %d", len(syms))
	}
}

func TestExtractSymbols_MixedExportedUnexported(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.go")
	os.WriteFile(p, []byte("package p\nfunc Exported() {}\nfunc private() {}\ntype ExportedType struct{}\ntype privateType struct{}\n"), 0644)

	syms, err := ExtractSymbols("example.com/p", dir, []string{p})
	if err != nil {
		t.Fatalf("ExtractSymbols: %v", err)
	}
	names := make(map[string]bool)
	for _, s := range syms {
		names[s.Name] = true
	}
	if !names["Exported"] || !names["ExportedType"] {
		t.Error("expected only Exported and ExportedType")
	}
	if names["private"] || names["privateType"] {
		t.Error("private identifiers should not be present")
	}
}

// ---------------------------------------------------------------------------
// ParseContent
// ---------------------------------------------------------------------------

func TestParseContent_Valid(t *testing.T) {
	node, fset, err := ParseContent("package p\nfunc F() {}\n")
	if err != nil {
		t.Fatalf("ParseContent error: %v", err)
	}
	if node == nil || fset == nil {
		t.Fatal("node or fset nil")
	}
	if node.Name.Name != "p" {
		t.Errorf("package name: expected p, got %s", node.Name.Name)
	}
}

func TestParseContent_Invalid(t *testing.T) {
	_, _, err := ParseContent("not go code {{{{")
	if err == nil {
		t.Error("expected error for invalid Go source")
	}
}

func TestParseContent_Empty(t *testing.T) {
	node, fset, err := ParseContent("")
	if err != nil {
		t.Fatalf("empty content should not error: %v", err)
	}
	if node == nil || fset == nil {
		t.Fatal("node or fset nil for empty content")
	}
	if node.Name.Name != "p" {
		t.Errorf("empty content parsed as package p: got %s", node.Name.Name)
	}
}

// ---------------------------------------------------------------------------
// FindIdentAt
// ---------------------------------------------------------------------------

func TestFindIdentAt_HappyPath(t *testing.T) {
	node, fset, err := ParseContent("package p\nfunc Exported() {}\n")
	if err != nil {
		t.Fatal(err)
	}
	// Exported is on line 2, around column 8
	ident := FindIdentAt(node, fset, 2, 8)
	if ident == nil {
		t.Fatal("FindIdentAt returned nil")
	}
	if ident.Name != "Exported" {
		t.Errorf("expected Exported, got %s", ident.Name)
	}
}

func TestFindIdentAt_OutOfRange(t *testing.T) {
	node, fset, err := ParseContent("package p\nfunc F() {}\n")
	if err != nil {
		t.Fatal(err)
	}
	// Line 999 is far beyond the 2-line file — should return nil, not panic
	ident := FindIdentAt(node, fset, 999, 999)
	if ident != nil {
		t.Errorf("expected nil for out-of-range position, got %v", ident)
	}
}

func TestFindIdentAt_LineZero(t *testing.T) {
	node, fset, err := ParseContent("package p\nfunc F() {}\n")
	if err != nil {
		t.Fatal(err)
	}
	ident := FindIdentAt(node, fset, 0, 1)
	if ident != nil {
		t.Errorf("expected nil for line 0, got %v", ident)
	}
}

// ---------------------------------------------------------------------------
// ResolvePackageName
// ---------------------------------------------------------------------------

// TestResolvePackageName_NotInImports verifies that ResolvePackageName
// returns "" when an identifier is not a known import.
// Note: ident.Obj is NEVER set by parser.ParseFile (no type-checking/scope
// built), so the ident.Obj != nil branch in ResolvePackageName is unreachable
// without go/types. The meaningful check is that non-import idents → "".
func TestResolvePackageName_NotInImports(t *testing.T) {
	src := `package p
import "fmt"
func F() {
	x := 1
	_ = x
}
`
	node, _, err := ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	// "x" is a local var, not an import → returns "".
	result := ResolvePackageName(node, &ast.Ident{Name: "x"})
	if result != "" {
		t.Errorf("expected empty for local 'x', got %q", result)
	}

	// "NoExist" is not in imports → returns "".
	result = ResolvePackageName(node, &ast.Ident{Name: "NoExist"})
	if result != "" {
		t.Errorf("expected empty for nonexistent ident, got %q", result)
	}
}

func TestResolvePackageName_NamedImport(t *testing.T) {
	src := `package p
import "fmt"
import "io"
`
	node, _, err := ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	result := ResolvePackageName(node, &ast.Ident{Name: "fmt"})
	if result != "fmt" {
		t.Errorf("expected fmt, got %q", result)
	}
	result = ResolvePackageName(node, &ast.Ident{Name: "io"})
	if result != "io" {
		t.Errorf("expected io, got %q", result)
	}
}

func TestResolvePackageName_Alias(t *testing.T) {
	src := `package p
import myfmt "fmt"
import myio "io"
`
	node, _, err := ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}
	result := ResolvePackageName(node, &ast.Ident{Name: "myfmt"})
	if result != "fmt" {
		t.Errorf("expected fmt (via alias myfmt), got %q", result)
	}
	result = ResolvePackageName(node, &ast.Ident{Name: "myio"})
	if result != "io" {
		t.Errorf("expected io (via alias myio), got %q", result)
	}
}

func TestResolvePackageName_NotAnImport(t *testing.T) {
	src := `package p
import "fmt"
`
	node, _, err := ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	result := ResolvePackageName(node, &ast.Ident{Name: "NoExist"})
	if result != "" {
		t.Errorf("expected empty for nonexistent import, got %q", result)
	}
}