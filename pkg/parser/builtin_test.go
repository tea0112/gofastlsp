package parser

import (
	"testing"
)

// TestResolvePackageName_BuiltinIdentifiers verifies that ResolvePackageName
// returns "" for built-in identifiers (error, make, append, cap, etc.) rather
// than attempting a DB lookup or crashing.  The built-in package has no import
// path, so built-ins must resolve to "" just like local definitions.
func TestResolvePackageName_BuiltinIdentifiers(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		findLine int
		findCol  int
		ident    string
	}{
		{
			name:     "error",
			src:      "package main\nfunc main() { err := error(nil) }\n",
			findLine: 2,
			findCol:  21,
			ident:    "error",
		},
		{
			name:     "make",
			src:      "package main\nfunc main() { x := make([]int, 0) }\n",
			findLine: 2,
			findCol:  19,
			ident:    "make",
		},
		{
			name:     "append",
			src:      "package main\nfunc main() { _ = append([]int{}, 1) }\n",
			findLine: 2,
			findCol:  18,
			ident:    "append",
		},
		{
			name:     "cap",
			src:      "package main\nfunc main() { _ = cap([]int{}) }\n",
			findLine: 2,
			findCol:  18,
			ident:    "cap",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			file, fset, err := ParseContent(tc.src)
			if err != nil {
				t.Fatalf("ParseContent error: %v", err)
			}

			ident := FindIdentAt(file, fset, tc.findLine, tc.findCol)
			if ident == nil {
				t.Fatalf("FindIdentAt returned nil for built-in %q at line %d col %d",
					tc.ident, tc.findLine, tc.findCol)
			}
			if ident.Name != tc.ident {
				t.Fatalf("expected ident %q, got %q", tc.ident, ident.Name)
			}

			pkgName := ResolvePackageName(file, ident)
			if pkgName != "" {
				t.Errorf("built-in %q must resolve to %q, got %q",
					tc.ident, "", pkgName)
			}
		})
	}
}

// TestFindIdentAt_BuiltinIdentifiers verifies that FindIdentAt correctly
// locates built-in identifiers in source code without crashing.
func TestFindIdentAt_BuiltinIdentifiers(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		findLine int
		findCol  int
		expected string
	}{
		{
			name:     "error_nil",
			src:      "package main\nfunc main() { err := error(nil) }\n",
			findLine: 2,
			findCol:  21,
			expected: "error",
		},
		{
			name:     "make_slice",
			src:      "package main\nfunc main() { x := make([]int, 0) }\n",
			findLine: 2,
			findCol:  19,
			expected: "make",
		},
		{
			name:     "append_int",
			src:      "package main\nfunc main() { _ = append([]int{}, 1) }\n",
			findLine: 2,
			findCol:  18,
			expected: "append",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			file, fset, err := ParseContent(tc.src)
			if err != nil {
				t.Fatalf("ParseContent error: %v", err)
			}

			ident := FindIdentAt(file, fset, tc.findLine, tc.findCol)
			if ident == nil {
				t.Fatalf("FindIdentAt returned nil for %q at line %d col %d",
					tc.expected, tc.findLine, tc.findCol)
			}
			if ident.Name != tc.expected {
				t.Errorf("expected ident %q, got %q", tc.expected, ident.Name)
			}
		})
	}
}