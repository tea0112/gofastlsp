// pkg/index/store.go
// Pure-Go SQLite storage layer. No CGO required.
package index

import (
	"database/sql"
	"fmt"
	"go/ast"
	"strings"

	"fastlsp/pkg/parser"

	_ "modernc.org/sqlite"
)

// Store manages the persistent symbol index.
type Store struct {
	db     *sql.DB
	dbPath string
}

// NewStore opens (or creates) the SQLite index at dbPath.
func NewStore(dbPath string) (*Store, error) {
	dsn := dbPath + "?_pragma=mmap_size=134217728&_pragma=cache_size=-1000&_pragma=synchronous=OFF"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	s := &Store{db: db, dbPath: dbPath}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close closes the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := []string{
		`CREATE TABLE IF NOT EXISTS packages (
			id INTEGER PRIMARY KEY,
			path TEXT UNIQUE NOT NULL,
			dir TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS symbols (
			id INTEGER PRIMARY KEY,
			pkg_id INTEGER NOT NULL,
			pkg_path TEXT NOT NULL,
			name TEXT NOT NULL,
			kind TEXT NOT NULL,
			file_path TEXT NOT NULL,
			line INTEGER NOT NULL,
			col INTEGER NOT NULL,
			signature TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_symbols_name ON symbols(name)`,
		`CREATE INDEX IF NOT EXISTS idx_symbols_pkg_name ON symbols(pkg_id, name)`,
		`CREATE INDEX IF NOT EXISTS idx_symbols_pkg_path ON symbols(pkg_path, name)`,
	}
	for _, stmt := range schema {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	// Add pkg_path column to existing DBs that predate it.
	// Safe to run on every open: column-already-exists error is ignored.
	s.db.Exec(`ALTER TABLE symbols ADD COLUMN pkg_path TEXT`)
	return nil
}

// InsertPackage inserts a package if not already present.
func (s *Store) InsertPackage(pkgPath, dir string) error {
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO packages(path, dir) VALUES(?,?)`,
		pkgPath, dir,
	)
	return err
}

// PackageID returns the integer ID for a package path.
func (s *Store) PackageID(pkgPath string) (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM packages WHERE path = ?`, pkgPath).Scan(&id)
	return id, err
}

// InsertSymbols bulk-inserts symbols for a package using a transaction + prepared statement.
// pkgPath is stored directly in the symbols row to avoid cross-goroutine transaction races.
func (s *Store) InsertSymbols(pkgPath string, symbols []parser.Symbol) error {
	if len(symbols) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(
		`INSERT INTO symbols(pkg_id, pkg_path, name, kind, file_path, line, col, signature) VALUES(?,?,?,?,?,?,?,?)`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, sym := range symbols {
		_, err := stmt.Exec(0, pkgPath, sym.Name, sym.Kind, sym.FilePath, sym.Line, sym.Column, sym.Signature)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// LookupDefinition looks up a symbol by package path and name.
// Queries directly on pkg_path to avoid cross-goroutine transaction isolation issues.
func (s *Store) LookupDefinition(pkgPath, symbolName string) (*parser.Symbol, error) {
	var sym parser.Symbol
	err := s.db.QueryRow(`
		SELECT name, kind, file_path, line, col, signature, pkg_path
		FROM symbols
		WHERE pkg_path = ? AND name = ?
		LIMIT 1
	`, pkgPath, symbolName).Scan(&sym.Name, &sym.Kind, &sym.FilePath, &sym.Line, &sym.Column, &sym.Signature, &sym.PackagePath)
	if err != nil {
		return nil, err
	}
	return &sym, nil
}

// CountSymbols returns the total number of symbol rows in the DB.
// Useful for tests verifying the DB was populated.
func (s *Store) CountSymbols() (int, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM symbols").Scan(&n)
	return n, err
}

// LookupSymbolAny finds a symbol by name across all packages.
func (s *Store) LookupSymbolAny(symbolName string) ([]parser.Symbol, error) {
	rows, err := s.db.Query(`
		SELECT pkg_path, name, kind, file_path, line, col, signature
		FROM symbols
		WHERE name = ?
		LIMIT 50
	`, symbolName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var symbols []parser.Symbol
	for rows.Next() {
		var sym parser.Symbol
		if err := rows.Scan(&sym.PackagePath, &sym.Name, &sym.Kind, &sym.FilePath, &sym.Line, &sym.Column, &sym.Signature); err != nil {
			continue
		}
		symbols = append(symbols, sym)
	}
	return symbols, nil
}

// ResolveImportFromAST maps an import alias to its path within an AST file.
func ResolveImportFromAST(file *ast.File, alias string) string {
	for _, imp := range file.Imports {
		name := imp.Name
		pkgPath := strings.Trim(imp.Path.Value, `"`)
		if name == nil {
			name = &ast.Ident{Name: lastSegment(pkgPath)}
		}
		if name.Name == alias {
			return pkgPath
		}
	}
	return ""
}

func lastSegment(p string) string {
	idx := strings.LastIndex(p, "/")
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}

var _ = ResolveImportFromAST // staged for future use