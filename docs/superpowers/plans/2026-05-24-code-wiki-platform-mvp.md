# Code Wiki Platform MVP - Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Phase 1 MVP of the Code Wiki platform with Go backend + Vue.js frontend that can index Android Framework codebases, provide full-text search via SQLite FTS5, and serve a code browsing UI to replace OpenGrok.

**Architecture:** Modular monolith in Go (Gin framework) with internal packages for indexing, search, auth, and models. PostgreSQL stores metadata/user data; per-repo SQLite databases store code knowledge graphs with FTS5 full-text indexes. Vue.js 3 frontend with Element Plus UI library and Monaco Editor for code display.

**Tech Stack:** Go 1.21+, Gin, GORM, PostgreSQL 16, SQLite 3, Redis 7, Vue.js 3, TypeScript, Vite, Element Plus, Monaco Editor

**Plan structure:** Three sub-plans — (A) Backend Core, (B) Frontend App, (C) Integration & Polish. Each produces independently testable software.

---

## Sub-Plan A: Backend Core

### A-1: Module initialization

```bash
mkdir -p backend/cmd/server backend/internal/{models,config,repository,middleware,api,indexer,search,auth,callgraph,ai} backend/migrations backend/pkg/shared
cd backend && go mod init github.com/weicheng/code-wiki
```

---

### Task A-1: Go project scaffold

**Files:**
- Create: `backend/go.mod`
- Create: `backend/cmd/server/main.go`
- Create: `backend/internal/config/config.go`

- [ ] **Step 1: Initialize Go module**

```bash
go mod init github.com/weicheng/code-wiki
```
Expected: `go.mod` created at `backend/go.mod`.

- [ ] **Step 2: Write `cmd/server/main.go`**

```go
package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/weicheng/code-wiki/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"ok"}`)
	})

	addr := fmt.Sprintf(":%s", cfg.Port)
	log.Printf("server starting on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
```

- [ ] **Step 3: Write `internal/config/config.go`**

```go
package config

import "os"

type Config struct {
	Port       string
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	RedisAddr  string
}

func Load() (*Config, error) {
	return &Config{
		Port:       envOrDefault("PORT", "8080"),
		DBHost:     envOrDefault("DB_HOST", "localhost"),
		DBPort:     envOrDefault("DB_PORT", "5432"),
		DBUser:     envOrDefault("DB_USER", "postgres"),
		DBPassword: envOrDefault("DB_PASSWORD", "postgres"),
		DBName:     envOrDefault("DB_NAME", "codewiki"),
		RedisAddr:  envOrDefault("REDIS_ADDR", "localhost:6379"),
	}, nil
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
```

- [ ] **Step 4: Run the server**

```bash
cd backend && go run cmd/server/main.go
```
Expected: `server starting on :8080`

- [ ] **Step 5: Test health endpoint**

```bash
curl http://localhost:8080/health
```
Expected: `{"status":"ok"}`

- [ ] **Step 6: Commit**

```bash
git add backend/go.mod backend/cmd/ backend/internal/config/
git commit -m "feat: scaffold Go project with config and health endpoint"
```

---

### Task A-2: PostgreSQL database setup and models

**Files:**
- Create: `backend/internal/models/user.go`
- Create: `backend/internal/models/repository.go`
- Create: `backend/internal/models/base.go`
- Create: `backend/internal/repository/db.go`
- Create: `backend/migrations/001_init.sql`
- Create: `backend/internal/repository/db_test.go`

- [ ] **Step 1: Write `internal/models/base.go`**

```go
package models

import (
	"time"

	"gorm.io/gorm"
)

type BaseModel struct {
	ID        string         `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}
```

- [ ] **Step 2: Write `internal/models/user.go`**

```go
package models

type User struct {
	BaseModel
	Email    string `gorm:"uniqueIndex;not null" json:"email"`
	Name     string `gorm:"not null" json:"name"`
	Password string `gorm:"not null" json:"-"`
	Role     string `gorm:"default:'reader'" json:"role"`
}
```

- [ ] **Step 3: Write `internal/models/repository.go`**

```go
package models

import "time"

type Repository struct {
	BaseModel
	Name     string    `gorm:"not null" json:"name"`
	Path     string    `gorm:"uniqueIndex;not null" json:"path"`
	URL      string    `json:"url"`
	Branch   string    `gorm:"default:'main'" json:"branch"`
	Language string    `json:"language"`
	Status   string    `gorm:"default:'pending'" json:"status"`
	Stats    string    `json:"stats" gorm:"type:text"`
	LastIndexed *time.Time `json:"last_indexed"`
}
```

- [ ] **Step 4: Write `migrations/001_init.sql`**

```sql
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE users (
    id UUID DEFAULT gen_random_uuid() PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    name VARCHAR(255) NOT NULL,
    password VARCHAR(255) NOT NULL,
    role VARCHAR(50) DEFAULT 'reader',
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    deleted_at TIMESTAMP
);

CREATE TABLE repositories (
    id UUID DEFAULT gen_random_uuid() PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    path VARCHAR(1024) UNIQUE NOT NULL,
    url VARCHAR(2048),
    branch VARCHAR(255) DEFAULT 'main',
    language VARCHAR(50),
    status VARCHAR(50) DEFAULT 'pending',
    stats TEXT,
    last_indexed TIMESTAMP,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    deleted_at TIMESTAMP
);

CREATE TABLE indexing_jobs (
    id UUID DEFAULT gen_random_uuid() PRIMARY KEY,
    repo_id UUID REFERENCES repositories(id) ON DELETE CASCADE,
    status VARCHAR(50) DEFAULT 'pending',
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    error_message TEXT,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_repositories_status ON repositories(status);
CREATE INDEX idx_indexing_jobs_repo_id ON indexing_jobs(repo_id);
```

- [ ] **Step 5: Write `internal/repository/db.go`**

```go
package repository

import (
	"fmt"

	"github.com/weicheng/code-wiki/internal/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func NewDB(cfg *config.Config) (*gorm.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName,
	)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}
	return db, nil
}
```

- [ ] **Step 6: Write test to verify DB connection `internal/repository/db_test.go`**

```go
package repository

import (
	"testing"

	"github.com/weicheng/code-wiki/internal/config"
)

func TestNewDB_ValidConfig(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Skip("config not available for test")
	}
	db, err := NewDB(cfg)
	if err != nil {
		t.Fatalf("NewDB() returned error: %v", err)
	}
	if db == nil {
		t.Fatal("NewDB() returned nil db")
	}
}
```

- [ ] **Step 7: Run test to verify it fails (no DB running)**

```bash
cd backend && go test ./internal/repository/ -v -run TestNewDB_ValidConfig
```

- [ ] **Step 8: Run migration**

```bash
psql -U postgres -c "CREATE DATABASE codewiki;"
psql -U postgres -d codewiki -f backend/migrations/001_init.sql
```

- [ ] **Step 9: Commit**

```bash
git add backend/internal/models/ backend/internal/repository/ backend/migrations/
git commit -m "feat: add PostgreSQL models and database connection"
```

---

### Task A-3: Indexer engine - tree-sitter parsing

**Files:**
- Create: `backend/internal/indexer/symbol.go`
- Create: `backend/internal/indexer/parser.go`
- Create: `backend/internal/indexer/parser_test.go`
- Create: `backend/internal/indexer/graphstore.go`
- Create: `backend/internal/indexer/graphstore_test.go`

- [ ] **Step 1: Install tree-sitter Go bindings**

```bash
cd backend && go get github.com/smacker/go-tree-sitter
```

- [ ] **Step 2: Write `internal/indexer/symbol.go`**

```go
package indexer

type SymbolKind string

const (
	SymbolFunction SymbolKind = "function"
	SymbolClass    SymbolKind = "class"
	SymbolMethod   SymbolKind = "method"
	SymbolVariable SymbolKind = "variable"
	SymbolInterface SymbolKind = "interface"
)

type Symbol struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Kind       SymbolKind `json:"kind"`
	FilePath   string     `json:"file_path"`
	StartLine  int        `json:"start_line"`
	EndLine    int        `json:"end_line"`
	DocComment string     `json:"doc_comment"`
}

type EdgeType string

const (
	EdgeCalls     EdgeType = "calls"
	EdgeImports   EdgeType = "imports"
	EdgeExtends   EdgeType = "extends"
	EdgeImplements EdgeType = "implements"
)

type Edge struct {
	SourceID string   `json:"source_id"`
	TargetID string   `json:"target_id"`
	Type     EdgeType `json:"type"`
}
```

- [ ] **Step 3: Write `internal/indexer/parser.go`**

```go
package indexer

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/java"
)

type Parser struct {
	langMap map[string]func(string) (*sitter.Parser, error)
}

func NewParser() *Parser {
	return &Parser{
		langMap: map[string]func(string) (*sitter.Parser, error){
			".java":    javaParser,
			".kt":      kotlinParser,
			".kts":     kotlinParser,
		},
	}
}

func javaParser(path string) (*sitter.Parser, error) {
	p := sitter.NewParser()
	p.SetLanguage(java.GetLanguage())
	return p, nil
}

func kotlinParser(path string) (*sitter.Parser, error) {
	return nil, fmt.Errorf("kotlin parser not yet implemented")
}

func (p *Parser) ParseFile(filePath string) ([]*Symbol, []*Edge, error) {
	ext := filepath.Ext(filePath)
	makeParser, ok := p.langMap[ext]
	if !ok {
		return nil, nil, fmt.Errorf("unsupported file extension: %s", ext)
	}

	parser, err := makeParser(filePath)
	if err != nil {
		return nil, nil, err
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("read file %s: %w", filePath, err)
	}

	tree, err := parser.ParseCtx(context.Background(), nil, content)
	if err != nil {
		return nil, nil, fmt.Errorf("parse file %s: %w", filePath, err)
	}
	defer tree.Close()

	var symbols []*Symbol
	var edges []*Edge

	root := tree.RootNode()
	cursor := sitter.NewTreeCursor(root)
	defer cursor.Close()

	for {
		node := cursor.CurrentNode()
		switch node.Type() {
		case "class_declaration":
			sym := extractClass(node, content, filePath)
			symbols = append(symbols, sym)
		case "method_declaration":
			sym := extractMethod(node, content, filePath)
			symbols = append(symbols, sym)
		}

		if !cursor.GoToFirstChild() {
			for !cursor.GoToNextSibling() {
				if !cursor.GoToParent() {
					return symbols, edges, nil
				}
			}
		}
	}
}

func extractClass(node *sitter.Node, content []byte, filePath string) *Symbol {
	var name string
	for i := uint32(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child.Type() == "identifier" {
			name = child.Content(content)
			break
		}
	}
	return &Symbol{
		Name:      name,
		Kind:      SymbolClass,
		FilePath:  filePath,
		StartLine: int(node.StartPosition().Row + 1),
		EndLine:   int(node.EndPosition().Row + 1),
	}
}

func extractMethod(node *sitter.Node, content []byte, filePath string) *Symbol {
	var name string
	for i := uint32(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child.Type() == "identifier" {
			name = child.Content(content)
			break
		}
	}
	return &Symbol{
		Name:      name,
		Kind:      SymbolMethod,
		FilePath:  filePath,
		StartLine: int(node.StartPosition().Row + 1),
		EndLine:   int(node.EndPosition().Row + 1),
	}
}

func (p *Parser) ParseDirectory(dirPath string) ([]*Symbol, []*Edge, error) {
	var allSymbols []*Symbol
	var allEdges []*Edge

	err := filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(path)
		if _, ok := p.langMap[ext]; !ok {
			return nil
		}
		symbols, edges, err := p.ParseFile(path)
		if err != nil {
			return err
		}
		allSymbols = append(allSymbols, symbols...)
		allEdges = append(allEdges, edges...)
		return nil
	})

	if err != nil {
		return nil, nil, err
	}
	return allSymbols, allEdges, nil
}
```

- [ ] **Step 4: Write `internal/indexer/parser_test.go`**

```go
package indexer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParser_ParseFile_JavaClass(t *testing.T) {
	dir := t.TempDir()
	content := `package com.example;
public class HelloWorld {
    public void greet(String name) {
        System.out.println("Hello, " + name);
    }
}`
	filePath := filepath.Join(dir, "HelloWorld.java")
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	p := NewParser()
	symbols, _, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error: %v", err)
	}
	if len(symbols) == 0 {
		t.Fatal("expected at least one symbol, got none")
	}
	foundClass := false
	foundMethod := false
	for _, sym := range symbols {
		if sym.Kind == SymbolClass && sym.Name == "HelloWorld" {
			foundClass = true
		}
		if sym.Kind == SymbolMethod && sym.Name == "greet" {
			foundMethod = true
		}
	}
	if !foundClass {
		t.Error("expected HelloWorld class symbol")
	}
	if !foundMethod {
		t.Error("expected greet method symbol")
	}
}

func TestParser_ParseFile_UnsupportedExtension(t *testing.T) {
	p := NewParser()
	_, _, err := p.ParseFile("/tmp/test.xyz")
	if err == nil {
		t.Fatal("expected error for unsupported extension")
	}
}
```

- [ ] **Step 5: Run parser tests**

```bash
cd backend && go test ./internal/indexer/ -v -run TestParser
```
Expected: All tests PASS.

- [ ] **Step 6: Write `internal/indexer/graphstore.go`**

```go
package indexer

import (
	"database/sql"
	"fmt"

	_ "github.com/mattn/go-sqlite3"
)

type GraphStore struct {
	db *sql.DB
}

func NewGraphStore(dbPath string) (*GraphStore, error) {
	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_synchronous=NORMAL")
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
	queries := []string{
		`CREATE TABLE IF NOT EXISTS symbols (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			kind TEXT NOT NULL,
			file_path TEXT NOT NULL,
			start_line INTEGER NOT NULL,
			end_line INTEGER NOT NULL,
			doc_comment TEXT DEFAULT ''
		)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS symbol_fts USING fts5(
			id, name, kind, file_path, content=symbols, content_rowid=rowid
		)`,
		`CREATE TABLE IF NOT EXISTS edges (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source_id TEXT NOT NULL,
			target_id TEXT NOT NULL,
			edge_type TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_source ON edges(source_id)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_target ON edges(target_id)`,
	}
	for _, q := range queries {
		if _, err := g.db.Exec(q); err != nil {
			return fmt.Errorf("migration failed: %s: %w", q, err)
		}
	}
	return nil
}

func (g *GraphStore) InsertSymbol(s *Symbol) error {
	query := `INSERT INTO symbols (id, name, kind, file_path, start_line, end_line, doc_comment) VALUES (?, ?, ?, ?, ?, ?, ?)`
	_, err := g.db.Exec(query, s.ID, s.Name, s.Kind, s.FilePath, s.StartLine, s.EndLine, s.DocComment)
	if err != nil {
		return fmt.Errorf("insert symbol: %w", err)
	}
	return nil
}

func (g *GraphStore) InsertSymbols(symbols []*Symbol) error {
	tx, err := g.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO symbols (id, name, kind, file_path, start_line, end_line, doc_comment) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare stmt: %w", err)
	}
	defer stmt.Close()

	for _, s := range symbols {
		if _, err := stmt.Exec(s.ID, s.Name, s.Kind, s.FilePath, s.StartLine, s.EndLine, s.DocComment); err != nil {
			return fmt.Errorf("insert symbol %s: %w", s.ID, err)
		}
	}
	return tx.Commit()
}

func (g *GraphStore) InsertEdge(e *Edge) error {
	query := `INSERT INTO edges (source_id, target_id, edge_type) VALUES (?, ?, ?)`
	_, err := g.db.Exec(query, e.SourceID, e.TargetID, e.Type)
	if err != nil {
		return fmt.Errorf("insert edge: %w", err)
	}
	return nil
}

func (g *GraphStore) Search(query string, limit int) ([]*Symbol, error) {
	ftsQuery := `SELECT s.id, s.name, s.kind, s.file_path, s.start_line, s.end_line, s.doc_comment FROM symbols s JOIN symbol_fts fts ON s.rowid = fts.rowid WHERE symbol_fts MATCH ? LIMIT ?`
	rows, err := g.db.Query(ftsQuery, query, limit)
	if err != nil {
		return nil, fmt.Errorf("fts search: %w", err)
	}
	defer rows.Close()

	var symbols []*Symbol
	for rows.Next() {
		sym := &Symbol{}
		if err := rows.Scan(&sym.ID, &sym.Name, &sym.Kind, &sym.FilePath, &sym.StartLine, &sym.EndLine, &sym.DocComment); err != nil {
			return nil, fmt.Errorf("scan symbol: %w", err)
		}
		symbols = append(symbols, sym)
	}
	return symbols, rows.Err()
}

func (g *GraphStore) Close() error {
	return g.db.Close()
}
```

- [ ] **Step 7: Write `internal/indexer/graphstore_test.go`**

```go
package indexer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGraphStore_InsertAndSearch(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	store, err := NewGraphStore(dbPath)
	if err != nil {
		t.Fatalf("NewGraphStore(): %v", err)
	}
	defer store.Close()

	sym := &Symbol{
		ID:        "sym-001",
		Name:      "calculateTotal",
		Kind:      SymbolMethod,
		FilePath:  "src/main/Main.java",
		StartLine: 10,
		EndLine:   20,
	}
	if err := store.InsertSymbol(sym); err != nil {
		t.Fatalf("InsertSymbol(): %v", err)
	}

	results, err := store.Search("calculateTotal", 10)
	if err != nil {
		t.Fatalf("Search(): %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one search result")
	}
	if results[0].Name != "calculateTotal" {
		t.Errorf("expected calculateTotal, got %s", results[0].Name)
	}
}

func TestGraphStore_BatchInsert(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test_batch.db")
	store, err := NewGraphStore(dbPath)
	if err != nil {
		t.Fatalf("NewGraphStore(): %v", err)
	}
	defer store.Close()

	symbols := []*Symbol{
		{ID: "s1", Name: "funcA", Kind: SymbolFunction, FilePath: "a.java", StartLine: 1, EndLine: 5},
		{ID: "s2", Name: "funcB", Kind: SymbolFunction, FilePath: "b.java", StartLine: 1, EndLine: 5},
	}
	if err := store.InsertSymbols(symbols); err != nil {
		t.Fatalf("InsertSymbols(): %v", err)
	}
	results, _ := store.Search("funcA", 10)
	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	}
}
```

- [ ] **Step 8: Run graph store tests**

```bash
cd backend && go test ./internal/indexer/ -v -run TestGraphStore
```
Expected: All tests PASS.

- [ ] **Step 9: Commit**

```bash
git add backend/internal/indexer/
git commit -m "feat: add tree-sitter parser and SQLite graph store"
```

---

### Task A-4: Auth service with JWT

**Files:**
- Create: `backend/internal/auth/service.go`
- Create: `backend/internal/auth/service_test.go`
- Create: `backend/internal/auth/handler.go`
- Create: `backend/internal/middleware/auth.go`

- [ ] **Step 1: Write `internal/auth/service.go`**

```go
package auth

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/weicheng/code-wiki/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrUserExists = errors.New("user already exists")

type Service struct {
	db        *gorm.DB
	jwtSecret []byte
}

func NewService(db *gorm.DB) *Service {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "default-secret-change-in-production"
	}
	return &Service{db: db, jwtSecret: []byte(secret)}
}

func (s *Service) Register(email, name, password string) (*models.User, error) {
	var existing models.User
	if result := s.db.Where("email = ?", email).First(&existing); result.Error == nil {
		return nil, ErrUserExists
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}
	user := &models.User{Email: email, Name: name, Password: string(hashed), Role: "reader"}
	if result := s.db.Create(user); result.Error != nil {
		return nil, fmt.Errorf("create user: %w", result.Error)
	}
	return user, nil
}

func (s *Service) Login(email, password string) (string, error) {
	var user models.User
	if result := s.db.Where("email = ?", email).First(&user); result.Error != nil {
		return "", ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return "", ErrInvalidCredentials
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  user.ID,
		"role": user.Role,
		"exp":  time.Now().Add(24 * time.Hour).Unix(),
	})
	tokenStr, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return tokenStr, nil
}

func (s *Service) ValidateToken(tokenStr string) (*models.User, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.jwtSecret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	var user models.User
	if result := s.db.First(&user, "id = ?", claims["sub"]); result.Error != nil {
		return nil, fmt.Errorf("user not found: %w", result.Error)
	}
	return &user, nil
}
```

- [ ] **Step 2: Write `internal/auth/service_test.go`**

```go
package auth

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/weicheng/code-wiki/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	dialector := postgres.New(postgres.Config{Conn: mockDB})
	db, err := gorm.Open(dialector, &gorm.Config{SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

func TestService_Register_Success(t *testing.T) {
	db, mock := setupTestDB(t)

	mock.ExpectQuery(`SELECT \* FROM "users" WHERE email = \$1 AND "users"."deleted_at" IS NULL ORDER BY "users"."id" LIMIT \$2`).
		WithArgs("test@example.com", 1).
		WillReturnError(gorm.ErrRecordNotFound)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "users"`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "name", "role"}).
			AddRow("user-1", "test@example.com", "Test User", "reader"))
	mock.ExpectCommit()

	svc := &Service{db: db, jwtSecret: []byte("test-secret")}
	user, err := svc.Register("test@example.com", "Test User", "password123")
	if err != nil {
		t.Fatalf("Register() error: %v", err)
	}
	if user.Email != "test@example.com" {
		t.Errorf("expected test@example.com, got %s", user.Email)
	}
}

func TestService_Login_InvalidCredentials(t *testing.T) {
	db, mock := setupTestDB(t)

	mock.ExpectQuery(`SELECT \* FROM "users" WHERE email = \$1 AND "users"."deleted_at" IS NULL ORDER BY "users"."id" LIMIT \$2`).
		WithArgs("wrong@example.com", 1).
		WillReturnError(gorm.ErrRecordNotFound)

	svc := &Service{db: db, jwtSecret: []byte("test-secret")}
	_, err := svc.Login("wrong@example.com", "password")
	if err == nil {
		t.Fatal("expected error for invalid credentials")
	}
}
```

- [ ] **Step 3: Write `internal/auth/handler.go`**

```go
package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

type RegisterInput struct {
	Email    string `json:"email" binding:"required,email"`
	Name     string `json:"name" binding:"required"`
	Password string `json:"password" binding:"required,min=6"`
}

type LoginInput struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) Register(c *gin.Context) {
	var input RegisterInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	user, err := h.service.Register(input.Email, input.Name, input.Password)
	if err != nil {
		if err == ErrUserExists {
			c.JSON(http.StatusConflict, gin.H{"error": "user already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"user": user})
}

func (h *Handler) Login(c *gin.Context) {
	var input LoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	token, err := h.service.Login(input.Email, input.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token})
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	auth := r.Group("/auth")
	auth.POST("/register", h.Register)
	auth.POST("/login", h.Login)
}
```

- [ ] **Step 4: Write `internal/middleware/auth.go`**

```go
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/auth"
)

func AuthMiddleware(authService *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing authorization header"})
			return
		}
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization format"})
			return
		}
		user, err := authService.ValidateToken(parts[1])
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		c.Set("user", user)
		c.Next()
	}
}
```

- [ ] **Step 5: Run auth tests**

```bash
cd backend && go test ./internal/auth/ -v
```
Expected: All tests PASS.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/auth/ backend/internal/middleware/auth.go
git commit -m "feat: add auth service with JWT token support"
```

---

### Task A-5: API server with Gin

**Files:**
- Create: `backend/internal/api/router.go`
- Create: `backend/internal/api/repository_handler.go`
- Create: `backend/internal/api/search_handler.go`
- Create: `backend/internal/api/router_test.go`

- [ ] **Step 1: Install Gin dependencies**

```bash
cd backend && go get github.com/gin-gonic/gin github.com/gin-contrib/cors
```

- [ ] **Step 2: Write `internal/api/router.go`**

```go
package api

import (
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/auth"
	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/middleware"
)

func NewRouter(authService *auth.Service, graphStoreFactory func(string) (*indexer.GraphStore, error)) *gin.Engine {
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	api := r.Group("/api/v1")

	auth.NewHandler(authService).RegisterRoutes(api)

	protected := api.Group("")
	protected.Use(middleware.AuthMiddleware(authService))
	{
		NewRepositoryHandler().RegisterRoutes(protected)
		NewSearchHandler(graphStoreFactory).RegisterRoutes(protected)
	}

	return r
}
```

- [ ] **Step 3: Write `internal/api/repository_handler.go`**

```go
package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/models"
)

type RepositoryHandler struct{}

func NewRepositoryHandler() *RepositoryHandler {
	return &RepositoryHandler{}
}

func (h *RepositoryHandler) List(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"repositories": []models.Repository{},
	})
}

func (h *RepositoryHandler) Create(c *gin.Context) {
	var repo models.Repository
	if err := c.ShouldBindJSON(&repo); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"repository": repo})
}

func (h *RepositoryHandler) Get(c *gin.Context) {
	id := c.Param("id")
	c.JSON(http.StatusOK, gin.H{"repository": models.Repository{BaseModel: models.BaseModel{ID: id}}})
}

func (h *RepositoryHandler) RegisterRoutes(r *gin.RouterGroup) {
	repos := r.Group("/repos")
	repos.GET("", h.List)
	repos.POST("", h.Create)
	repos.GET("/:id", h.Get)
}
```

- [ ] **Step 4: Write `internal/api/search_handler.go`**

```go
package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/indexer"
)

type SearchHandler struct {
	graphStoreFactory func(string) (*indexer.GraphStore, error)
}

func NewSearchHandler(factory func(string) (*indexer.GraphStore, error)) *SearchHandler {
	return &SearchHandler{graphStoreFactory: factory}
}

func (h *SearchHandler) Search(c *gin.Context) {
	query := c.Query("q")
	limit := 20

	results, err := h.searchInStore("default", query, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "search failed"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"results": results, "query": query})
}

func (h *SearchHandler) searchInStore(repoID, query string, limit int) ([]*indexer.Symbol, error) {
	store, err := h.graphStoreFactory(repoID)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.Search(query, limit)
}

func (h *SearchHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/search", h.Search)
}
```

- [ ] **Step 5: Write `internal/api/router_test.go`**

```go
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHealthEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/health", nil)
	r.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
	var body map[string]string
	json.Unmarshal(w.Body.Bytes(), &body)
	if body["status"] != "ok" {
		t.Errorf("expected ok, got %s", body["status"])
	}
}
```

- [ ] **Step 6: Run API tests**

```bash
cd backend && go test ./internal/api/ -v
```
Expected: All tests PASS.

- [ ] **Step 7: Update `cmd/server/main.go`**

```go
package main

import (
	"log"

	"github.com/weicheng/code-wiki/internal/api"
	"github.com/weicheng/code-wiki/internal/auth"
	"github.com/weicheng/code-wiki/internal/config"
	"github.com/weicheng/code-wiki/internal/indexer"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	authService := auth.NewService(nil)

	graphStoreFactory := func(repoID string) (*indexer.GraphStore, error) {
		return indexer.NewGraphStore("./data/" + repoID + ".db")
	}

	router := api.NewRouter(authService, graphStoreFactory)

	addr := ":" + cfg.Port
	log.Printf("server starting on %s", addr)
	if err := router.Run(addr); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
```

- [ ] **Step 8: Run server and verify endpoints**

```bash
cd backend && go run cmd/server/main.go &
sleep 2
curl http://localhost:8080/api/v1/repos
```
Expected: `{"repositories":[]}`

```bash
curl -X POST http://localhost:8080/api/v1/auth/register -H "Content-Type: application/json" -d '{"email":"test@codewiki.local","name":"Test","password":"password123"}'
```

- [ ] **Step 9: Commit**

```bash
git add backend/internal/api/ backend/cmd/server/main.go
git commit -m "feat: add Gin API server with auth, repo, and search endpoints"
```

---

## Sub-Plan B: Frontend App

### B-1: Vue.js project scaffold

```bash
npm create vite@latest frontend -- --template vue-ts
cd frontend
npm install
npm install vue-router@4 pinia element-plus @element-plus/icons-vue
npm install monaco-editor @types/node -D
```

---

### Task B-1: Vue.js scaffold with routing

**Files:**
- Create: `frontend/src/router/index.ts`
- Create: `frontend/src/views/HomePage.vue`
- Create: `frontend/src/views/LoginPage.vue`
- Create: `frontend/src/views/ReposPage.vue`
- Create: `frontend/src/views/SearchPage.vue`
- Create: `frontend/src/views/CodeViewPage.vue`
- Modify: `frontend/src/main.ts`
- Modify: `frontend/src/App.vue`

- [ ] **Step 1: Write `src/router/index.ts`**

```typescript
import { createRouter, createWebHistory } from 'vue-router'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: () => import('@/views/HomePage.vue') },
    { path: '/login', name: 'login', component: () => import('@/views/LoginPage.vue') },
    { path: '/repos', name: 'repos', component: () => import('@/views/ReposPage.vue') },
    { path: '/repos/:id', name: 'repo-detail', component: () => import('@/views/RepoDetailPage.vue') },
    { path: '/search', name: 'search', component: () => import('@/views/SearchPage.vue') },
    { path: '/code/:repoId/*', name: 'code-view', component: () => import('@/views/CodeViewPage.vue') },
  ],
})

export default router
```

- [ ] **Step 2: Write `src/main.ts`**

```typescript
import { createApp } from 'vue'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import * as ElementPlusIconsVue from '@element-plus/icons-vue'
import { createPinia } from 'pinia'
import router from './router'
import App from './App.vue'

const app = createApp(App)
app.use(ElementPlus)
app.use(createPinia())
app.use(router)

for (const [key, component] of Object.entries(ElementPlusIconsVue)) {
  app.component(key, component)
}

app.mount('#app')
```

- [ ] **Step 3: Write `src/App.vue`**

```vue
<template>
  <el-container style="min-height: 100vh">
    <el-header>
      <el-menu mode="horizontal" router>
        <el-menu-item index="/">Code Wiki</el-menu-item>
        <el-menu-item index="/repos">Repositories</el-menu-item>
        <el-menu-item index="/search">Search</el-menu-item>
        <el-menu-item index="/login" v-if="!isLoggedIn">Login</el-menu-item>
      </el-menu>
    </el-header>
    <el-main>
      <router-view />
    </el-main>
  </el-container>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const isLoggedIn = computed(() => !!localStorage.getItem('token'))
</script>
```

- [ ] **Step 4: Write `src/views/HomePage.vue`**

```vue
<template>
  <div>
    <h1>Welcome to Code Wiki</h1>
    <p>Internal code documentation and knowledge sharing platform.</p>
  </div>
</template>
```

- [ ] **Step 5: Write `src/views/LoginPage.vue`**

```vue
<template>
  <div style="max-width: 400px; margin: 100px auto">
    <h2>Login</h2>
    <el-form @submit.prevent="handleLogin">
      <el-form-item label="Email">
        <el-input v-model="email" type="email" />
      </el-form-item>
      <el-form-item label="Password">
        <el-input v-model="password" type="password" show-password />
      </el-form-item>
      <el-button type="primary" native-type="submit" :loading="loading">Login</el-button>
    </el-form>
    <p v-if="error" style="color: red">{{ error }}</p>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'

const email = ref('')
const password = ref('')
const loading = ref(false)
const error = ref('')
const router = useRouter()

async function handleLogin() {
  loading.value = true
  error.value = ''
  try {
    const res = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email: email.value, password: password.value }),
    })
    if (!res.ok) {
      const data = await res.json()
      error.value = data.error || 'Login failed'
      return
    }
    const data = await res.json()
    localStorage.setItem('token', data.token)
    router.push('/repos')
  } catch (e) {
    error.value = 'Network error'
  } finally {
    loading.value = false
  }
}
</script>
```

- [ ] **Step 6: Write `src/views/ReposPage.vue`**

```vue
<template>
  <div>
    <h2>Repositories</h2>
    <el-table :data="repos" style="width: 100%">
      <el-table-column prop="name" label="Name" />
      <el-table-column prop="language" label="Language" />
      <el-table-column prop="status" label="Status" />
      <el-table-column label="Actions">
        <template #default="scope">
          <el-button size="small" @click="viewRepo(scope.row.id)">View</el-button>
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'

interface Repo {
  id: string
  name: string
  language: string
  status: string
}

const repos = ref<Repo[]>([])
const router = useRouter()

onMounted(async () => {
  const res = await fetch('/api/v1/repos')
  const data = await res.json()
  repos.value = data.repositories || []
})

function viewRepo(id: string) {
  router.push(`/repos/${id}`)
}
</script>
```

- [ ] **Step 7: Write `src/views/SearchPage.vue`**

```vue
<template>
  <div>
    <h2>Search Symbols</h2>
    <el-input v-model="query" placeholder="Enter search query" @keyup.enter="doSearch" style="max-width: 600px">
      <template #append>
        <el-button @click="doSearch">Search</el-button>
      </template>
    </el-input>
    <el-table :data="results" style="margin-top: 20px; width: 100%">
      <el-table-column prop="name" label="Symbol" />
      <el-table-column prop="kind" label="Kind" />
      <el-table-column prop="file_path" label="File" />
      <el-table-column prop="start_line" label="Line" />
    </el-table>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'

interface Symbol {
  id: string
  name: string
  kind: string
  file_path: string
  start_line: number
}

const query = ref('')
const results = ref<Symbol[]>([])

async function doSearch() {
  if (!query.value) return
  const token = localStorage.getItem('token')
  const res = await fetch(`/api/v1/search?q=${encodeURIComponent(query.value)}`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  const data = await res.json()
  results.value = data.results || []
}
</script>
```

- [ ] **Step 8: Write `src/views/CodeViewPage.vue`**

```vue
<template>
  <div>
    <h2>Code View</h2>
    <p>Repository: {{ repoId }}</p>
    <p>File: {{ filePath }}</p>
    <div ref="editorContainer" style="height: 600px; border: 1px solid #ddd"></div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import * as monaco from 'monaco-editor'

const route = useRoute()
const repoId = route.params.repoId as string
const filePath = ref(route.params.pathMatch?.join('/') || '')
const editorContainer = ref<HTMLElement | null>(null)

onMounted(() => {
  if (editorContainer.value) {
    monaco.editor.create(editorContainer.value, {
      value: '// Loading code...',
      language: 'java',
      theme: 'vs-dark',
      readOnly: true,
    })
  }
})
</script>
```

- [ ] **Step 9: Create `src/views/RepoDetailPage.vue`**

```vue
<template>
  <div>
    <h2>{{ repo?.name || 'Repository' }}</h2>
    <p>Status: {{ repo?.status }}</p>
    <el-button type="primary" @click="startIndexing">Start Indexing</el-button>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'

interface Repo {
  id: string
  name: string
  status: string
}

const route = useRoute()
const repo = ref<Repo | null>(null)

onMounted(async () => {
  const token = localStorage.getItem('token')
  const res = await fetch(`/api/v1/repos/${route.params.id}`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  if (res.ok) {
    const data = await res.json()
    repo.value = data.repository
  }
})

async function startIndexing() {
  const token = localStorage.getItem('token')
  await fetch(`/api/v1/repos/${route.params.id}/index`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${token}` },
  })
}
</script>
```

- [ ] **Step 10: Setup proxy in `vite.config.ts`**

```typescript
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve } from 'path'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
    },
  },
  server: {
    port: 3000,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
})
```

- [ ] **Step 11: Run frontend dev server**

```bash
cd frontend && npm run dev
```
Expected: Dev server starts at http://localhost:3000

- [ ] **Step 12: Commit**

```bash
git add frontend/
git commit -m "feat: scaffold Vue.js frontend with routing, auth, search, and code view"
```

---

## Sub-Plan C: Integration & Polish

### Task C-1: End-to-end search flow test

**Files:**
- Create: `backend/internal/api/integration_test.go`

- [ ] **Step 1: Write `internal/api/integration_test.go`**

```go
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/auth"
	"github.com/weicheng/code-wiki/internal/indexer"
)

func TestSearchIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authSvc := auth.NewService(nil)

	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	store, err := indexer.NewGraphStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sym := &indexer.Symbol{
		ID:        "sym-1", Name: "onCreate", Kind: indexer.SymbolMethod,
		FilePath:  "src/MainActivity.java", StartLine: 15, EndLine: 25,
	}
	store.InsertSymbol(sym)
	store.Close()

	factory := func(repoID string) (*indexer.GraphStore, error) {
		return indexer.NewGraphStore(dbPath)
	}

	router := NewRouter(authSvc, factory)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/search?q=onCreate", nil)
	router.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var body map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &body)

	results := body["results"].([]interface{})
	if len(results) == 0 {
		t.Fatal("expected at least one search result")
	}
}
```

- [ ] **Step 2: Run integration test**

```bash
cd backend && go test ./internal/api/ -v -run TestSearchIntegration
```
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add backend/internal/api/integration_test.go
git commit -m "test: add integration test for search flow"
```

---

### Task C-2: Docker Compose setup for development

**Files:**
- Create: `docker-compose.yml`
- Create: `backend/Dockerfile`
- Create: `frontend/Dockerfile`
- Create: `frontend/nginx.conf`

- [ ] **Step 1: Write `docker-compose.yml`**

```yaml
version: "3.8"

services:
  db:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: postgres
      POSTGRES_PASSWORD: postgres
      POSTGRES_DB: codewiki
    ports:
      - "5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data
      - ./backend/migrations:/docker-entrypoint-initdb.d

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"

  backend:
    build:
      context: ./backend
      dockerfile: Dockerfile
    ports:
      - "8080:8080"
    environment:
      PORT: "8080"
      DB_HOST: db
      DB_PORT: "5432"
      DB_USER: postgres
      DB_PASSWORD: postgres
      DB_NAME: codewiki
      REDIS_ADDR: redis:6379
      JWT_SECRET: dev-secret-change-in-prod
    depends_on:
      - db
      - redis
    volumes:
      - ./data:/app/data

  frontend:
    build:
      context: ./frontend
      dockerfile: Dockerfile
    ports:
      - "3000:80"
    depends_on:
      - backend

volumes:
  pgdata:
```

- [ ] **Step 2: Write `backend/Dockerfile`**

```dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o server ./cmd/server

FROM alpine:3.19
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=builder /app/server .
EXPOSE 8080
CMD ["./server"]
```

- [ ] **Step 3: Write `frontend/Dockerfile`**

```dockerfile
FROM node:20-alpine AS builder
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:alpine
COPY --from=builder /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
```

- [ ] **Step 4: Write `frontend/nginx.conf`**

```nginx
server {
    listen 80;
    server_name localhost;

    location / {
        root /usr/share/nginx/html;
        index index.html;
        try_files $uri $uri/ /index.html;
    }

    location /api/ {
        proxy_pass http://backend:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }
}
```

- [ ] **Step 5: Generate go.sum, verify full stack**

```bash
cd backend && go mod tidy
```

- [ ] **Step 6: Start full stack with Docker Compose**

```bash
docker compose up -d
sleep 5
curl http://localhost:8080/api/v1/repos
```
Expected: `{"repositories":[]}`

- [ ] **Step 7: Stop and verify**

```bash
docker compose down
```

- [ ] **Step 8: Commit**

```bash
git add docker-compose.yml backend/Dockerfile frontend/Dockerfile frontend/nginx.conf
git commit -m "feat: add Docker Compose setup for full-stack development"
```

---

## Acceptance Criteria Checklist

### Backend Core (Sub-Plan A)

- [ ] Go server starts and responds to `/health` endpoint
- [ ] PostgreSQL connection established, migrations run successfully
- [ ] Tree-sitter parser extracts class and method symbols from Java files
- [ ] SQLite graph store saves symbols and supports FTS5 full-text search
- [ ] User can register (POST `/api/v1/auth/register`) and receive a user object
- [ ] User can login (POST `/api/v1/auth/login`) and receive a JWT token
- [ ] Protected endpoints return 401 without valid token
- [ ] Search endpoint `/api/v1/search?q=onCreate` returns matching symbols
- [ ] Repository list endpoint `/api/v1/repos` returns repository array

### Frontend App (Sub-Plan B)

- [ ] Vue.js app starts at `localhost:3000`
- [ ] Navigation menu shows: Code Wiki, Repositories, Search
- [ ] Login page authenticates and stores JWT token
- [ ] Repositories page displays repository list from API
- [ ] Search page submits query and displays results table
- [ ] Code view page loads Monaco Editor with placeholder content

### Integration (Sub-Plan C)

- [ ] Full-text search integration test passes (indexer → store → API → response)
- [ ] `docker compose up` starts postgres, redis, backend, frontend
- [ ] Backend responds to API requests through docker compose
- [ ] Frontend serves pages through nginx proxy in docker compose

### Performance Baseline (MVP)

- [ ] Search response time < 500ms for queries on < 10K symbols
- [ ] Indexing speed > 10,000 lines/minute for Java files
- [ ] Frontend page load time < 3 seconds on first load

---

## Summary

**Total Tasks:** A-1 through A-5, B-1, C-1 through C-2 = 8 tasks

**Time Estimate:** 3-5 days for MVP (single developer)

**Next Steps After MVP:**
- Add Kotlin tree-sitter parser for Android Framework
- Implement AI code explanation via OpenAI/Anthropic API
- Build visual call graph using D3.js
- Add incremental indexing with file watchers
- Implement RBAC and SSO integration
