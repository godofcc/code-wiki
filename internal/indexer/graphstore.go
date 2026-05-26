package indexer

import (
	"database/sql"
	"fmt"
	"log"

	appErrors "github.com/weicheng/code-wiki/internal/errors"
	"github.com/weicheng/code-wiki/internal/models"

	_ "github.com/mattn/go-sqlite3"
)

type GraphStore struct {
	db      *sql.DB
	hasFTS5 bool
}

func NewGraphStore(dbPath string) (*GraphStore, error) {
	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	store := &GraphStore{db: db}
	if err := store.migrate(); err != nil {
		return nil, err
	}
	return store, nil
}

func (g *GraphStore) migrate() error {
	baseQueries := []string{
		`CREATE TABLE IF NOT EXISTS symbols (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			qualified_name TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL,
			file_path TEXT NOT NULL,
			start_line INTEGER NOT NULL,
			end_line INTEGER,
			language TEXT DEFAULT '',
			visibility TEXT DEFAULT '',
			is_exported BOOLEAN DEFAULT 0,
			is_async BOOLEAN DEFAULT 0,
			is_static BOOLEAN DEFAULT 0,
			is_abstract BOOLEAN DEFAULT 0,
			signature TEXT DEFAULT '',
			doc_comment TEXT DEFAULT '',
			package_name TEXT DEFAULT '',
			repo_id TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS edges (
			id TEXT PRIMARY KEY,
			source_id TEXT NOT NULL,
			target_id TEXT NOT NULL,
			type TEXT NOT NULL,
			provenance TEXT NOT NULL DEFAULT 'tree-sitter',
			synthesized_by TEXT DEFAULT '',
			file_path TEXT DEFAULT '',
			start_line INTEGER DEFAULT 0,
			repo_id TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS files (
			id TEXT PRIMARY KEY,
			repo_id TEXT NOT NULL,
			path TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			language TEXT DEFAULT '',
			size INTEGER DEFAULT 0,
			modified_at DATETIME,
			indexed_at DATETIME,
			node_count INTEGER DEFAULT 0,
			error_count INTEGER DEFAULT 0,
			UNIQUE(repo_id, path)
		)`,
		`CREATE TABLE IF NOT EXISTS unresolved_refs (
			id TEXT PRIMARY KEY,
			repo_id TEXT NOT NULL,
			file_path TEXT NOT NULL,
			line INTEGER NOT NULL,
			symbol_name TEXT NOT NULL,
			import_path TEXT DEFAULT '',
			context TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_symbols_repo ON symbols(repo_id)`,
		`CREATE INDEX IF NOT EXISTS idx_symbols_kind ON symbols(kind)`,
		`CREATE INDEX IF NOT EXISTS idx_symbols_file ON symbols(file_path)`,
		`CREATE INDEX IF NOT EXISTS idx_symbols_qname ON symbols(qualified_name)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_source ON edges(source_id)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_target ON edges(target_id)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_type ON edges(type)`,
		`CREATE INDEX IF NOT EXISTS idx_files_hash ON files(content_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_files_repo_path ON files(repo_id, path)`,
		`CREATE INDEX IF NOT EXISTS idx_unresolved_repo ON unresolved_refs(repo_id)`,
	}
	for _, q := range baseQueries {
		if _, err := g.db.Exec(q); err != nil {
			return fmt.Errorf("migration failed: %s: %w", q, err)
		}
	}

	g.hasFTS5 = true
	ftsQueries := []string{
		`CREATE VIRTUAL TABLE IF NOT EXISTS symbols_fts USING fts5(
			name, qualified_name, signature, doc_comment, package_name,
			content='symbols', content_rowid='rowid'
		)`,
		`CREATE TRIGGER IF NOT EXISTS symbols_ai AFTER INSERT ON symbols BEGIN
			INSERT INTO symbols_fts(rowid, name, qualified_name, signature, doc_comment, package_name)
			VALUES (new.rowid, new.name, new.qualified_name, new.signature, new.doc_comment, new.package_name);
		END`,
		`CREATE TRIGGER IF NOT EXISTS symbols_ad AFTER DELETE ON symbols BEGIN
			INSERT INTO symbols_fts(symbols_fts, rowid, name, qualified_name, signature, doc_comment, package_name)
			VALUES ('delete', old.rowid, old.name, old.qualified_name, old.signature, old.doc_comment, old.package_name);
		END`,
	}
	for _, q := range ftsQueries {
		if _, err := g.db.Exec(q); err != nil {
			log.Printf("FTS5 not available, falling back to LIKE-based search: %v", err)
			g.hasFTS5 = false
			break
		}
	}

	return nil
}

func (g *GraphStore) InsertSymbols(symbols []*models.Symbol) error {
	if len(symbols) == 0 {
		return nil
	}
	tx, err := g.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO symbols
		(id, name, qualified_name, kind, file_path, start_line, end_line,
		 language, visibility, is_exported, is_async, is_static, is_abstract,
		 signature, doc_comment, package_name, repo_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare stmt: %w", err)
	}
	defer stmt.Close()

	for _, s := range symbols {
		if _, err := stmt.Exec(s.ID, s.Name, s.QualifiedName, s.Kind, s.FilePath,
			s.StartLine, s.EndLine, s.Language, s.Visibility,
			s.IsExported, s.IsAsync, s.IsStatic, s.IsAbstract,
			s.Signature, s.DocComment, s.Package, s.RepoID); err != nil {
			return fmt.Errorf("insert symbol %s: %w", s.ID, err)
		}
	}
	return tx.Commit()
}

func (g *GraphStore) InsertEdges(edges []*models.Edge) error {
	if len(edges) == 0 {
		return nil
	}
	tx, err := g.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO edges
		(id, source_id, target_id, type, provenance, synthesized_by, file_path, start_line, repo_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare stmt: %w", err)
	}
	defer stmt.Close()

	for _, e := range edges {
		if _, err := stmt.Exec(e.ID, e.SourceID, e.TargetID, e.Type,
			e.Provenance, e.SynthesizedBy, e.FilePath, e.StartLine, e.RepoID); err != nil {
			return fmt.Errorf("insert edge %s: %w", e.ID, err)
		}
	}
	return tx.Commit()
}

func (g *GraphStore) InsertUnresolvedRefs(refs []*models.UnresolvedRef) error {
	if len(refs) == 0 {
		return nil
	}
	tx, err := g.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO unresolved_refs
		(id, repo_id, file_path, line, symbol_name, import_path, context, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare stmt: %w", err)
	}
	defer stmt.Close()

	for _, r := range refs {
		if _, err := stmt.Exec(r.ID, r.RepoID, r.FilePath, r.Line,
			r.SymbolName, r.ImportPath, r.Context, r.CreatedAt); err != nil {
			return fmt.Errorf("insert unresolved_ref %s: %w", r.ID, err)
		}
	}
	return tx.Commit()
}

func (g *GraphStore) Search(query string, limit, offset int) ([]*models.Symbol, error) {
	if !g.hasFTS5 {
		return g.FuzzSearch(query, limit, offset)
	}
	rows, err := g.db.Query(
		`SELECT id, name, qualified_name, kind, file_path, start_line, end_line,
			language, visibility, is_exported, is_async, is_static, is_abstract,
			signature, doc_comment, package_name, repo_id
		 FROM symbols_fts WHERE symbols_fts MATCH ? ORDER BY rank LIMIT ? OFFSET ?`,
		query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()
	return g.scanSymbols(rows)
}

func (g *GraphStore) FuzzSearch(query string, limit, offset int) ([]*models.Symbol, error) {
	escaped := escapeLike(query)
	rows, err := g.db.Query(
		`SELECT id, name, qualified_name, kind, file_path, start_line, end_line,
			language, visibility, is_exported, is_async, is_static, is_abstract,
			signature, doc_comment, package_name, repo_id
		 FROM symbols WHERE name LIKE ? ORDER BY name LIMIT ? OFFSET ?`,
		"%"+escaped+"%", limit, offset)
	if err != nil {
		return nil, fmt.Errorf("fuzz search: %w", err)
	}
	defer rows.Close()
	return g.scanSymbols(rows)
}

func (g *GraphStore) GetSymbolByID(id string) (*models.Symbol, error) {
	row := g.db.QueryRow(
		`SELECT id, name, qualified_name, kind, file_path, start_line, end_line,
			language, visibility, is_exported, is_async, is_static, is_abstract,
			signature, doc_comment, package_name, repo_id
		 FROM symbols WHERE id = ?`, id)
	sym := &models.Symbol{}
	if err := g.scanSymbol(row, sym); err != nil {
		return nil, err
	}
	return sym, nil
}

func (g *GraphStore) GetSymbolByQualifiedName(name string) (*models.Symbol, error) {
	row := g.db.QueryRow(
		`SELECT id, name, qualified_name, kind, file_path, start_line, end_line,
			language, visibility, is_exported, is_async, is_static, is_abstract,
			signature, doc_comment, package_name, repo_id
		 FROM symbols WHERE qualified_name = ?`, name)
	sym := &models.Symbol{}
	if err := g.scanSymbol(row, sym); err != nil {
		return nil, err
	}
	return sym, nil
}

func (g *GraphStore) GetSymbolsByFile(filePath string) ([]*models.Symbol, error) {
	rows, err := g.db.Query(
		`SELECT id, name, qualified_name, kind, file_path, start_line, end_line,
			language, visibility, is_exported, is_async, is_static, is_abstract,
			signature, doc_comment, package_name, repo_id
		 FROM symbols WHERE file_path = ? ORDER BY start_line`, filePath)
	if err != nil {
		return nil, fmt.Errorf("get symbols by file: %w", err)
	}
	defer rows.Close()
	return g.scanSymbols(rows)
}

func (g *GraphStore) GetEdgesByFile(filePath string) ([]*models.Edge, error) {
	rows, err := g.db.Query(
		`SELECT id, source_id, target_id, type, provenance, synthesized_by, file_path, start_line, repo_id
		 FROM edges WHERE file_path = ?`, filePath)
	if err != nil {
		return nil, fmt.Errorf("get edges by file: %w", err)
	}
	defer rows.Close()

	var edges []*models.Edge
	for rows.Next() {
		e := &models.Edge{}
		if err := rows.Scan(&e.ID, &e.SourceID, &e.TargetID, &e.Type,
			&e.Provenance, &e.SynthesizedBy, &e.FilePath, &e.StartLine, &e.RepoID); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		edges = append(edges, e)
	}
	return edges, rows.Err()
}

func (g *GraphStore) GetCallers(symbolID string, limit int) ([]*models.Symbol, error) {
	rows, err := g.db.Query(
		`SELECT s.id, s.name, s.qualified_name, s.kind, s.file_path, s.start_line, s.end_line,
			s.language, s.visibility, s.is_exported, s.is_async, s.is_static, s.is_abstract,
			s.signature, s.doc_comment, s.package_name, s.repo_id
		 FROM symbols s
		 JOIN edges e ON e.source_id = s.id
		 WHERE e.target_id = ? LIMIT ?`, symbolID, limit)
	if err != nil {
		return nil, fmt.Errorf("get callers: %w", err)
	}
	defer rows.Close()
	return g.scanSymbols(rows)
}

func (g *GraphStore) GetCallees(symbolID string, limit int) ([]*models.Symbol, error) {
	rows, err := g.db.Query(
		`SELECT s.id, s.name, s.qualified_name, s.kind, s.file_path, s.start_line, s.end_line,
			s.language, s.visibility, s.is_exported, s.is_async, s.is_static, s.is_abstract,
			s.signature, s.doc_comment, s.package_name, s.repo_id
		 FROM symbols s
		 JOIN edges e ON e.target_id = s.id
		 WHERE e.source_id = ? LIMIT ?`, symbolID, limit)
	if err != nil {
		return nil, fmt.Errorf("get callees: %w", err)
	}
	defer rows.Close()
	return g.scanSymbols(rows)
}

func (g *GraphStore) UpsertFile(f *models.File) error {
	_, err := g.db.Exec(`INSERT OR REPLACE INTO files
		(id, repo_id, path, content_hash, language, size, modified_at, indexed_at, node_count, error_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, f.RepoID, f.Path, f.ContentHash, f.Language, f.Size,
		f.ModifiedAt, f.IndexedAt, f.NodeCount, f.ErrorCount)
	if err != nil {
		return fmt.Errorf("upsert file: %w", err)
	}
	return nil
}

func (g *GraphStore) GetFileByHash(repoID, hash string) (*models.File, error) {
	row := g.db.QueryRow(
		`SELECT id, repo_id, path, content_hash, language, size, modified_at, indexed_at, node_count, error_count
		 FROM files WHERE repo_id = ? AND content_hash = ?`, repoID, hash)
	f := &models.File{}
	if err := row.Scan(&f.ID, &f.RepoID, &f.Path, &f.ContentHash, &f.Language,
		&f.Size, &f.ModifiedAt, &f.IndexedAt, &f.NodeCount, &f.ErrorCount); err != nil {
		if err == sql.ErrNoRows {
			return nil, appErrors.ErrNotFound
		}
		return nil, err
	}
	return f, nil
}

func (g *GraphStore) GetUnresolvedRefs(repoID string) ([]*models.UnresolvedRef, error) {
	rows, err := g.db.Query(
		`SELECT id, repo_id, file_path, line, symbol_name, import_path, context, created_at
		 FROM unresolved_refs WHERE repo_id = ?`, repoID)
	if err != nil {
		return nil, fmt.Errorf("get unresolved refs: %w", err)
	}
	defer rows.Close()

	var refs []*models.UnresolvedRef
	for rows.Next() {
		r := &models.UnresolvedRef{}
		if err := rows.Scan(&r.ID, &r.RepoID, &r.FilePath, &r.Line,
			&r.SymbolName, &r.ImportPath, &r.Context, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan unresolved ref: %w", err)
		}
		refs = append(refs, r)
	}
	return refs, rows.Err()
}

func (g *GraphStore) DeleteUnresolvedRefsByFile(filePath string) error {
	_, err := g.db.Exec("DELETE FROM unresolved_refs WHERE file_path = ?", filePath)
	return err
}

func (g *GraphStore) DeleteByFilePath(filePath string) error {
	_, err := g.db.Exec("DELETE FROM symbols WHERE file_path = ?", filePath)
	return err
}

func (g *GraphStore) DeleteEdgesByFilePath(filePath string) error {
	_, err := g.db.Exec("DELETE FROM edges WHERE file_path = ?", filePath)
	return err
}

func (g *GraphStore) ClearAll() error {
	if _, err := g.db.Exec("DELETE FROM symbols"); err != nil {
		return err
	}
	if _, err := g.db.Exec("DELETE FROM edges"); err != nil {
		return err
	}
	if _, err := g.db.Exec("DELETE FROM files"); err != nil {
		return err
	}
	if _, err := g.db.Exec("DELETE FROM unresolved_refs"); err != nil {
		return err
	}
	return nil
}

func (g *GraphStore) Close() error {
	return g.db.Close()
}

func (g *GraphStore) scanSymbol(row *sql.Row, sym *models.Symbol) error {
	err := row.Scan(&sym.ID, &sym.Name, &sym.QualifiedName, &sym.Kind, &sym.FilePath,
		&sym.StartLine, &sym.EndLine, &sym.Language, &sym.Visibility,
		&sym.IsExported, &sym.IsAsync, &sym.IsStatic, &sym.IsAbstract,
		&sym.Signature, &sym.DocComment, &sym.Package, &sym.RepoID)
	if err != nil {
		if err == sql.ErrNoRows {
			return appErrors.ErrNotFound
		}
		return fmt.Errorf("scan symbol: %w", err)
	}
	return nil
}

func (g *GraphStore) scanSymbols(rows *sql.Rows) ([]*models.Symbol, error) {
	var symbols []*models.Symbol
	for rows.Next() {
		sym := &models.Symbol{}
		if err := rows.Scan(&sym.ID, &sym.Name, &sym.QualifiedName, &sym.Kind, &sym.FilePath,
			&sym.StartLine, &sym.EndLine, &sym.Language, &sym.Visibility,
			&sym.IsExported, &sym.IsAsync, &sym.IsStatic, &sym.IsAbstract,
			&sym.Signature, &sym.DocComment, &sym.Package, &sym.RepoID); err != nil {
			return nil, fmt.Errorf("scan symbol: %w", err)
		}
		symbols = append(symbols, sym)
	}
	return symbols, rows.Err()
}

func escapeLike(s string) string {
	var b []byte
	for _, c := range s {
		switch c {
		case '%', '_', '\\':
			b = append(b, '\\')
		}
		b = append(b, byte(c))
	}
	return string(b)
}