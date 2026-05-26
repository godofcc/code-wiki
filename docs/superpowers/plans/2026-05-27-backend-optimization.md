# CodeWiki Backend Optimization Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Optimize the Go backend to fix critical bugs, align data models with architecture.md, add multi-repo support, incremental indexing, reference resolution, and FTS5 search.

**Architecture:** Layered progressive approach — fix critical bugs first, then extend the storage/extraction layers, then add new services. Each task produces a compilable, testable increment.

**Tech Stack:** Go 1.21, SQLite (mattn/go-sqlite3), tree-sitter (smacker/go-tree-sitter), Gin, GORM, fsnotify

---

## File Structure

### New Files
- `backend/internal/errors/errors.go` — Unified error definitions
- `backend/internal/models/symbol.go` — Symbol, Edge, File, UnresolvedRef, SymbolKind, EdgeType
- `backend/internal/models/task.go` — IndexTask model
- `backend/internal/indexer/graphstore_manager.go` — GraphStoreManager (connection pool)
- `backend/internal/indexer/languages/registry.go` — Language parser registry
- `backend/internal/indexer/languages/java.go` — Java LanguageParser implementation
- `backend/internal/indexer/languages/kotlin.go` — Kotlin LanguageParser implementation
- `backend/internal/resolution/resolver.go` — Reference resolver pipeline
- `backend/internal/resolution/import_resolver.go` — Import path resolver
- `backend/internal/resolution/name_matcher.go` — Name-based fallback resolver
- `backend/internal/resolution/framework_resolver.go` — Framework detector interface
- `backend/internal/api/symbol_handler.go` — Symbol detail/callers/callees endpoints
- `backend/internal/api/task_handler.go` — Async index task endpoints
- `backend/internal/api/respond.go` — Unified error response helper

### Modified Files
- `backend/go.mod` — Fix Go version, remove postgres driver
- `backend/internal/config/config.go` — Expand with all config fields
- `backend/internal/models/base.go` — Fix rand.Read error handling
- `backend/internal/models/repository.go` — Change Stats to structured JSON
- `backend/internal/repository/db.go` — Add migrations for new tables, configurable log level
- `backend/internal/indexer/symbol.go` — Remove (migrate to models/symbol.go)
- `backend/internal/indexer/graphstore.go` — Full rewrite: new schema, FTS5, batch edges, new methods
- `backend/internal/indexer/indexer.go` — Full rewrite: incremental indexing, worker pool
- `backend/internal/indexer/parser.go` — Refactor to LanguageParser interface
- `backend/internal/indexer/watcher.go` — Fix filepath.Base bug, use GraphStoreManager
- `backend/internal/api/router.go` — New routes, CORS fix, remove generateID
- `backend/internal/api/search_handler.go` — FTS5 search, offset, GraphStoreManager
- `backend/internal/api/repository_handler.go` — Async indexing, path validation, error handling
- `backend/internal/callgraph/service.go` — Use GraphStoreManager
- `backend/internal/auth/service.go` — Require JWT_SECRET, bcrypt
- `backend/internal/cli/cli.go` — Graceful shutdown, slog
- `backend/cmd/code-wiki/main.go` — slog, better arg parsing
- `backend/Dockerfile` — Fix entry point

### Deleted Files
- `backend/internal/indexer/symbol.go` — Migrated to `models/symbol.go`

---

## Task 1: Fix Critical Bugs (go.mod, Dockerfile, base model)

**Files:**
- Modify: `backend/go.mod`
- Modify: `backend/Dockerfile`
- Modify: `backend/internal/models/base.go`

- [ ] **Step 1: Fix go.mod Go version**

Change `go 1.26.1` to `go 1.21` and remove unused `gorm.io/driver/postgres`.

```go
// backend/go.mod — change the first line from:
// go 1.26.1
// to:
// go 1.21
// and remove the line with gorm.io/driver/postgres
```

- [ ] **Step 2: Fix Dockerfile entry point**

```dockerfile
# backend/Dockerfile
FROM golang:1.21-alpine AS builder

RUN apk add --no-cache gcc musl-dev sqlite-dev

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=1 GOOS=linux go build -o /code-wiki ./cmd/code-wiki

FROM alpine:3.19

RUN apk add --no-cache sqlite-libs ca-certificates

WORKDIR /root/

COPY --from=builder /code-wiki .

EXPOSE 8080

CMD ["./code-wiki", "server"]
```

- [ ] **Step 3: Fix NewID error handling in base.go**

Replace the ignored `rand.Read` error:

```go
package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/gorm"
)

func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand: failed to generate ID: " + err.Error())
	}
	return hex.EncodeToString(b)
}

type BaseModel struct {
	ID        string         `gorm:"primaryKey;default:''" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}
```

- [ ] **Step 4: Run tests to verify**

Run: `cd backend && go build ./...`
Expected: Build succeeds

- [ ] **Step 5: Commit**

```bash
git add backend/go.mod backend/Dockerfile backend/internal/models/base.go
git commit -m "fix: go version, Dockerfile entry point, NewID error handling"
```

---

## Task 2: Unified Errors Package

**Files:**
- Create: `backend/internal/errors/errors.go`

- [ ] **Step 1: Create errors package**

```go
package errors

import "errors"

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
	ErrInvalidInput  = errors.New("invalid input")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrForbidden     = errors.New("forbidden")
)
```

- [ ] **Step 2: Build check**

Run: `cd backend && go build ./...`
Expected: Build succeeds

- [ ] **Step 3: Commit**

```bash
git add backend/internal/errors/
git commit -m "feat: add unified errors package"
```

---

## Task 3: Data Model Extension (Symbol, Edge, File, UnresolvedRef)

**Files:**
- Create: `backend/internal/models/symbol.go`
- Create: `backend/internal/models/task.go`
- Modify: `backend/internal/models/repository.go`

- [ ] **Step 1: Create models/symbol.go with all extended types**

```go
package models

import "time"

type SymbolKind string

const (
	SymbolFile       SymbolKind = "file"
	SymbolModule     SymbolKind = "module"
	SymbolClass      SymbolKind = "class"
	SymbolStruct     SymbolKind = "struct"
	SymbolInterface  SymbolKind = "interface"
	SymbolTrait      SymbolKind = "trait"
	SymbolFunction   SymbolKind = "function"
	SymbolMethod     SymbolKind = "method"
	SymbolProperty   SymbolKind = "property"
	SymbolField      SymbolKind = "field"
	SymbolVariable   SymbolKind = "variable"
	SymbolConstant   SymbolKind = "constant"
	SymbolEnum       SymbolKind = "enum"
	SymbolEnumMember SymbolKind = "enum_member"
	SymbolTypeAlias  SymbolKind = "type_alias"
	SymbolNamespace  SymbolKind = "namespace"
	SymbolParameter  SymbolKind = "parameter"
	SymbolImport     SymbolKind = "import"
	SymbolExport     SymbolKind = "export"
	SymbolRoute      SymbolKind = "route"
	SymbolComponent  SymbolKind = "component"
)

type EdgeType string

const (
	EdgeContains     EdgeType = "contains"
	EdgeCalls        EdgeType = "calls"
	EdgeImports      EdgeType = "imports"
	EdgeExports     EdgeType = "exports"
	EdgeExtends     EdgeType = "extends"
	EdgeImplements   EdgeType = "implements"
	EdgeReferences   EdgeType = "references"
	EdgeTypeOf      EdgeType = "type_of"
	EdgeReturns     EdgeType = "returns"
	EdgeInstantiates EdgeType = "instantiates"
	EdgeOverrides   EdgeType = "overrides"
	EdgeDecorates  EdgeType = "decorates"
)

type Symbol struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	QualifiedName string     `json:"qualified_name"`
	Kind          SymbolKind `json:"kind"`
	FilePath      string     `json:"file_path"`
	StartLine     int        `json:"start_line"`
	EndLine       int        `json:"end_line"`
	Language      string     `json:"language"`
	Visibility    string     `json:"visibility"`
	IsExported    bool       `json:"is_exported"`
	IsAsync       bool       `json:"is_async"`
	IsStatic      bool       `json:"is_static"`
	IsAbstract    bool       `json:"is_abstract"`
	Signature     string     `json:"signature"`
	DocComment    string     `json:"doc_comment"`
	Package       string     `json:"package"`
	RepoID        string     `json:"repo_id"`
}

type Edge struct {
	ID            string   `json:"id"`
	SourceID      string   `json:"source_id"`
	TargetID      string   `json:"target_id"`
	Type          EdgeType `json:"type"`
	Provenance    string   `json:"provenance"`
	SynthesizedBy string   `json:"synthesized_by"`
	FilePath      string   `json:"file_path"`
	StartLine     int      `json:"start_line"`
	RepoID        string   `json:"repo_id"`
}

type File struct {
	ID          string    `json:"id"`
	RepoID      string    `json:"repo_id"`
	Path        string    `json:"path"`
	ContentHash string    `json:"content_hash"`
	Language    string    `json:"language"`
	Size        int64     `json:"size"`
	ModifiedAt  time.Time `json:"modified_at"`
	IndexedAt   time.Time `json:"indexed_at"`
	NodeCount   int       `json:"node_count"`
	ErrorCount  int       `json:"error_count"`
}

type UnresolvedRef struct {
	ID          string    `json:"id"`
	RepoID      string    `json:"repo_id"`
	FilePath    string    `json:"file_path"`
	Line        int       `json:"line"`
	SymbolName  string    `json:"symbol_name"`
	ImportPath  string    `json:"import_path"`
	Context     string    `json:"context"`
	CreatedAt   time.Time `json:"created_at"`
}
```

- [ ] **Step 2: Create models/task.go**

```go
package models

import "time"

type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
)

type IndexTask struct {
	ID        string     `gorm:"primaryKey" json:"id"`
	RepoID    string     `gorm:"index;not null" json:"repo_id"`
	Status    TaskStatus `gorm:"default:'pending'" json:"status"`
	Progress  int        `json:"progress"`
	Error     string     `json:"error,omitempty"`
	StartedAt *time.Time `json:"started_at"`
	EndAt     *time.Time `json:"end_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}
```

- [ ] **Step 3: Update models/repository.go — Stats as JSON**

```go
package models

import "time"

type Repository struct {
	BaseModel
	Name        string     `gorm:"not null" json:"name"`
	Path        string     `gorm:"uniqueIndex;not null" json:"path"`
	URL         string     `json:"url"`
	Branch      string     `gorm:"default:'main'" json:"branch"`
	Language    string     `json:"language"`
	Status      string     `gorm:"default:'pending'" json:"status"`
	Stats       string     `json:"stats" gorm:"type:text"`
	LastIndexed *time.Time `json:"last_indexed"`
}

type RepoStats struct {
	SymbolCount int `json:"symbol_count"`
	EdgeCount   int `json:"edge_count"`
	FileCount   int `json:"file_count"`
}
```

- [ ] **Step 4: Build check**

Run: `cd backend && go build ./...`
Expected: Build succeeds (old indexer/symbol.go still exists, will be updated in Task 5)

- [ ] **Step 5: Commit**

```bash
git add backend/internal/models/symbol.go backend/internal/models/task.go backend/internal/models/repository.go
git commit -m "feat: extended data models — Symbol, Edge, File, UnresolvedRef, IndexTask, RepoStats"
```

---

## Task 4: Expand Config and Fix CORS/Auth

**Files:**
- Modify: `backend/internal/config/config.go`
- Modify: `backend/internal/auth/service.go`
- Modify: `backend/internal/api/router.go`

- [ ] **Step 1: Expand config with all fields**

```go
package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port          string
	DBPath        string
	JWTSecret     string
	AIProvider    string
	AIAPIKey      string
	AIModel       string
	AIBaseURL     string
	AIMaxTokens   int
	AllowedOrigins string
	IndexWorkers  int
	DataDir       string
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:           envOrDefault("PORT", "8080"),
		DBPath:         envOrDefault("DB_PATH", "./data/codewiki.db"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		AIProvider:     envOrDefault("AI_PROVIDER", "openai"),
		AIAPIKey:      os.Getenv("AI_API_KEY"),
		AIModel:       envOrDefault("AI_MODEL", "gpt-4o-mini"),
		AIBaseURL:     os.Getenv("AI_BASE_URL"),
		AIMaxTokens:   envOrDefaultInt("AI_MAX_TOKENS", 4096),
		AllowedOrigins: envOrDefault("ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:5173"),
		IndexWorkers:  envOrDefaultInt("INDEX_WORKERS", 10),
		DataDir:       envOrDefault("DATA_DIR", "./data"),
	}

	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET environment variable is required")
	}

	return cfg, nil
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envOrDefaultInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
```

- [ ] **Step 2: Fix auth/service.go — require JWT secret, use bcrypt**

```go
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/weicheng/code-wiki/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserExists        = errors.New("user already exists")
)

type Service struct {
	db        *gorm.DB
	jwtSecret []byte
}

func NewService(db *gorm.DB, jwtSecret string) *Service {
	return &Service{
		db:        db,
		jwtSecret: []byte(jwtSecret),
	}
}

func (s *Service) Register(email, name, password string) (*models.User, error) {
	var existing models.User
	if err := s.db.Where("email = ?", email).First(&existing).Error; err == nil {
		return nil, ErrUserExists
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		BaseModel: models.BaseModel{ID: models.NewID()},
		Email:     email,
		Name:      name,
		Password:  string(hashedPassword),
		Role:      "reader",
	}

	if err := s.db.Create(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

func (s *Service) Login(email, password string) (string, error) {
	var user models.User
	if err := s.db.Where("email = ?", email).First(&user).Error; err != nil {
		return "", ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return "", ErrInvalidCredentials
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  user.ID,
		"email": user.Email,
		"role": user.Role,
		"exp":  time.Now().Add(24 * time.Hour).Unix(),
		"iat":  time.Now().Unix(),
	})

	return token.SignedString(s.jwtSecret)
}

func (s *Service) ValidateToken(tokenStr string) (*models.User, error) {
	token, err := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return s.jwtSecret, nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}

	sub, ok := claims["sub"].(string)
	if !ok {
		return nil, errors.New("invalid token claims")
	}

	var user models.User
	if err := s.db.First(&user, "id = ?", sub).Error; err != nil {
		return nil, err
	}
	return &user, nil
}
```

- [ ] **Step 3: Fix router.go — CORS, remove generateID, use Config**

```go
package api

import (
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/ai"
	"github.com/weicheng/code-wiki/internal/auth"
	"github.com/weicheng/code-wiki/internal/callgraph"
	"github.com/weicheng/code-wiki/internal/config"
	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/middleware"
	"gorm.io/gorm"
)

func NewRouter(
	authService *auth.Service,
	db *gorm.DB,
	storeManager *indexer.GraphStoreManager,
	aiService *ai.Service,
	cfg *config.Config,
) *gin.Engine {
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Split(cfg.AllowedOrigins, ","),
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	api := r.Group("/api/v1")

	auth.NewHandler(authService).RegisterRoutes(api)

	protected := api.Group("")
	protected.Use(middleware.AuthMiddleware(authService))
	{
		callgraphService := callgraph.NewService(storeManager)
		callgraph.NewHandler(callgraphService).RegisterRoutes(protected)

		ai.NewHandler(aiService).RegisterRoutes(protected)
	}

	return r
}
```

- [ ] **Step 4: Build check**

Run: `cd backend && go build ./...`

This will fail because other files haven't been updated yet. We need to temporarily keep the old `NewRouter` signature working. Let's defer the router build check until after Task 5 when we update the remaining callers.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/config/config.go backend/internal/auth/service.go backend/internal/api/router.go
git commit -m "feat: expanded config, required JWT secret, fixed CORS, bcrypt passwords"
```

---

## Task 5: GraphStore Rewrite (Schema, FTS5, Batch Edges, New Methods)

**Files:**
- Modify: `backend/internal/indexer/graphstore.go`
- Create: `backend/internal/indexer/graphstore_manager.go`
- Delete: `backend/internal/indexer/symbol.go`

- [ ] **Step 1: Delete old symbol.go (types moved to models/symbol.go)**

Delete `backend/internal/indexer/symbol.go`.

- [ ] **Step 2: Create graphstore_manager.go**

```go
package indexer

import (
	"fmt"
	"path/filepath"
	"sync"
)

type GraphStoreManager struct {
	mu      sync.RWMutex
	stores  map[string]*GraphStore
	dataDir string
}

func NewGraphStoreManager(dataDir string) *GraphStoreManager {
	return &GraphStoreManager{
		stores:  make(map[string]*GraphStore),
		dataDir: filepath.Join(dataDir, "repos"),
	}
}

func (m *GraphStoreManager) GetStore(repoID string) (*GraphStore, error) {
	m.mu.RLock()
	store, ok := m.stores[repoID]
	m.mu.RUnlock()

	if ok {
		return store, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if store, ok := m.stores[repoID]; ok {
		return store, nil
	}

	dbPath := filepath.Join(m.dataDir, repoID+".db")
	newStore, err := NewGraphStore(dbPath)
	if err != nil {
		return nil, fmt.Errorf("open graph store for repo %s: %w", repoID, err)
	}
	m.stores[repoID] = newStore
	return newStore, nil
}

func (m *GraphStoreManager) CloseAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var firstErr error
	for id, store := range m.stores {
		if err := store.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(m.stores, id)
	}
	return firstErr
}

func (m *GraphStoreManager) RemoveStore(repoID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	store, ok := m.stores[repoID]
	if ok {
		if err := store.Close(); err != nil {
			return err
		}
		delete(m.stores, repoID)
	}
	return nil
}
```

- [ ] **Step 3: Rewrite graphstore.go with new schema, FTS5, all methods**

```go
package indexer

import (
	"database/sql"
	"fmt"

	"github.com/weicheng/code-wiki/internal/errors"
	appErrors "github.com/weicheng/code-wiki/internal/errors"
	"github.com/weicheng/code-wiki/internal/models"

	_ "github.com/mattn/go-sqlite3"
)

type GraphStore struct {
	db     *sql.DB
	repoID string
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
	queries := []string{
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
			repo_id TEXT NOT NULL DEFAULT '',
			FOREIGN KEY (source_id) REFERENCES symbols(id),
			FOREIGN KEY (target_id) REFERENCES symbols(id)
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
		`CREATE VIRTUAL TABLE IF NOT EXISTS symbols_fts USING fts5(
			name, qualified_name, signature, doc_comment, package_name,
			content='symbols', content_rowid='rowid'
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
		`CREATE TRIGGER IF NOT EXISTS symbols_ai AFTER INSERT ON symbols BEGIN
			INSERT INTO symbols_fts(rowid, name, qualified_name, signature, doc_comment, package_name)
			VALUES (new.rowid, new.name, new.qualified_name, new.signature, new.doc_comment, new.package_name);
		END`,
		`CREATE TRIGGER IF NOT EXISTS symbols_ad AFTER DELETE ON symbols BEGIN
			INSERT INTO symbols_fts(symbols_fts, rowid, name, qualified_name, signature, doc_comment, package_name)
			VALUES ('delete', old.rowid, old.name, old.qualified_name, old.signature, old.doc_comment, old.package_name);
		END`,
	}
	for _, q := range queries {
		if _, err := g.db.Exec(q); err != nil {
			return fmt.Errorf("migration failed: %s: %w", q, err)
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
```

Note: The `errors` import is from our own package. There's a naming conflict since `database/sql` also has errors but we use our own `ErrNotFound`. Let me fix — we should alias to avoid the name collision:

The import line should be:
```go
appErrors "github.com/weicheng/code-wiki/internal/errors"
```

And reference `appErrors.ErrNotFound` instead of `errors.ErrNotFound`. The `_ "github.com/mattn/go-sqlite3"` import stays. The `database/sql` import provides `sql.ErrNoRows` which we check.

- [ ] **Step 4: Delete old symbol.go**

```bash
rm backend/internal/indexer/symbol.go
```

- [ ] **Step 5: Build check**

Run: `cd backend && go build ./...`
Expected: Build will have compile errors in files that reference the old `indexer.Symbol`, `indexer.Edge`, etc. These will be fixed in subsequent tasks.

- [ ] **Step 6: Commit**

```bash
git add -A backend/internal/indexer/
git commit -m "feat: rewritten GraphStore with FTS5, new schema, batch edges, GraphStoreManager"
```

---

## Task 6: Language Parser Interface + Registry

**Files:**
- Create: `backend/internal/indexer/languages/registry.go`
- Create: `backend/internal/indexer/languages/java.go`
- Modify: `backend/internal/indexer/parser.go`

- [ ] **Step 1: Create languages/registry.go**

```go
package languages

import (
	"path/filepath"
	"sync"

	"github.com/weicheng/code-wiki/internal/models"
)

type LanguageParser interface {
	ParseFile(filePath string, content []byte) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error)
	ParseDirectory(dirPath string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error)
	SupportedExtensions() []string
}

var (
	registryMu sync.RWMutex
	registry   = map[string]LanguageParser{}
)

func Register(p LanguageParser) {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, ext := range p.SupportedExtensions() {
		registry[ext] = p
	}
}

func GetParser(filePath string) (LanguageParser, bool) {
	ext := filepath.Ext(filePath)
	registryMu.RLock()
	defer registryMu.RUnlock()
	p, ok := registry[ext]
	return p, ok
}

func AllParsers() map[string]LanguageParser {
	registryMu.RLock()
	defer registryMu.RUnlock()
	result := make(map[string]LanguageParser, len(registry))
	for k, v := range registry {
		result[k] = v
	}
	return result
}
```

- [ ] **Step 2: Create languages/java.go with edge extraction**

This file reimplements the Java parser using the `LanguageParser` interface with full edge extraction for calls, extends, implements, imports, contains, returns, references, and type_of.

```go
package languages

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smcker/go-tree-sitter/java"
	"github.com/weicheng/code-wiki/internal/models"
)

type JavaParser struct{}

func init() {
	Register(&JavaParser{})
}

func (p *JavaParser) SupportedExtensions() []string {
	return []string{".java"}
}

func (p *JavaParser) ParseFile(filePath string, content []byte) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(java.GetLanguage())
	defer parser.Close()

	tree, err := parser.ParseCtx(context.Background(), nil, content)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("parse file %s: %w", filePath, err)
	}
	defer tree.Close()

	return p.extractFromAST(tree.RootNode(), content, filePath)
}

func (p *JavaParser) ParseDirectory(dirPath string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	var allSymbols []*models.Symbol
	var allEdges []*models.Edge
	var allRefs []*models.UnresolvedRef

	err := filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "build" || name == "target" || name == ".gradle" {
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".java" {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read file %s: %w", path, err)
		}
		symbols, edges, refs, err := p.ParseFile(path, content)
		if err != nil {
			return nil
		}
		allSymbols = append(allSymbols, symbols...)
		allEdges = append(allEdges, edges...)
		allRefs = append(allRefs, refs...)
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return allSymbols, allEdges, allRefs, nil
}

func (p *JavaParser) extractFromAST(root *sitter.Node, content []byte, filePath string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	var symbols []*models.Symbol
	var edges []*models.Edge
	var refs []*models.UnresolvedRef
	var currentClassID string

	cursor := sitter.NewTreeCursor(root)
	defer cursor.Close()

	for {
		node := cursor.CurrentNode()

		switch node.Type() {
		case "class_declaration", "interface_declaration", "enum_declaration":
			sym := p.extractClassSymbol(node, content, filePath)
			if sym != nil {
				symbols = append(symbols, sym)
				currentClassID = sym.ID

				if node.Type() == "class_declaration" {
					pEdges, pRefs := p.extractClassEdges(node, content, filePath, sym)
					edges = append(edges, pEdges...)
					refs = append(refs, pRefs...)
				}
				if node.Type() == "interface_declaration" {
					pEdges, pRefs := p.extractInterfaceEdges(node, content, filePath, sym)
					edges = append(edges, pEdges...)
					refs = append(refs, pRefs...)
				}
			}
		case "method_declaration":
			sym := p.extractMethodSymbol(node, content, filePath)
			if sym != nil {
				if currentClassID != "" {
					sym.QualifiedName = currentClassID + "::" + sym.Name
					edges = append(edges, &models.Edge{
						ID:        hashID(currentClassID + "_contains_" + sym.ID),
						SourceID:  currentClassID,
						TargetID:  sym.ID,
						Type:      models.EdgeContains,
						Provenance: "tree-sitter",
						FilePath:  filePath,
						StartLine: int(node.StartPoint().Row) + 1,
						RepoID:    "",
					})
				}
				symbols = append(symbols, sym)

				mEdges, mRefs := p.extractMethodEdges(node, content, filePath, sym)
				edges = append(edges, mEdges...)
				refs = append(refs, mRefs...)
			}
		case "import_declaration":
			edge, ref := p.extractImport(node, content, filePath)
			if edge != nil {
				edges = append(edges, edge)
			}
			if ref != nil {
				refs = append(refs, ref)
			}
		case "field_declaration":
			sym := p.extractFieldSymbol(node, content, filePath, currentClassID)
			if sym != nil {
				symbols = append(symbols, sym)
				if currentClassID != "" {
					edges = append(edges, &models.Edge{
						ID:        hashID(currentClassID + "_contains_" + sym.ID),
						SourceID:  currentClassID,
						TargetID:  sym.ID,
						Type:      models.EdgeContains,
						Provenance: "tree-sitter",
						FilePath:  filePath,
						StartLine: int(node.StartPoint().Row) + 1,
					})
				}
			}
		}

		if !cursor.GoToFirstChild() {
			for !cursor.GoToNextSibling() {
				if !cursor.GoToParent() {
					return symbols, edges, refs, nil
				}
			}
		}
	}
}

func (p *JavaParser) extractClassSymbol(node *sitter.Node, content []byte, filePath string) *models.Symbol {
	name := ""
	childCount := node.NamedChildCount()
	var modifiers []string
	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		switch child.Type() {
		case "identifier":
			if name == "" {
				name = child.Content(content)
			}
		case "modifiers":
			modifiers = extractModifiers(child, content)
		}
	}

	kind := models.SymbolClass
	if node.Type() == "interface_declaration" {
		kind = models.SymbolInterface
	} else if node.Type() == "enum_declaration" {
		kind = models.SymbolEnum
	}

	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1
	visibility := "package"
	isAbstract := false
	for _, mod := range modifiers {
		switch mod {
		case "public":
			visibility = "public"
		case "private":
			visibility = "private"
		case "protected":
			visibility = "protected"
		case "abstract":
			isAbstract = true
		}
	}

	return &models.Symbol{
		ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(startLine)),
		Name:          name,
		QualifiedName: name,
		Kind:          kind,
		FilePath:      filePath,
		StartLine:     startLine,
		EndLine:       endLine,
		Language:      "java",
		Visibility:    visibility,
		IsAbstract:    isAbstract,
		IsExported:    visibility == "public",
	}
}

func (p *JavaParser) extractMethodSymbol(node *sitter.Node, content []byte, filePath string) *models.Symbol {
	name := ""
	var returnType string
	var modifiers []string
	var params []string
	childCount := node.NamedChildCount()

	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		switch child.Type() {
		case "identifier":
			if name == "" {
				name = child.Content(content)
			}
		case "formal_parameters":
			params = extractParameters(child, content)
		case "type_identifier", "void_type", "primitive_type":
			returnType = child.Content(content)
		case "modifiers":
			modifiers = extractModifiers(child, content)
		}
	}

	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1
	visibility := "package"
	isStatic := false
	isAsync := false
	isAbstract := false
	for _, mod := range modifiers {
		switch mod {
		case "public":
			visibility = "public"
		case "private":
			visibility = "private"
		case "protected":
			visibility = "protected"
		case "static":
			isStatic = true
		case "abstract":
			isAbstract = true
		}
	}

	sig := fmt.Sprintf("%s(%s)", name, strings.Join(params, ", "))
	if returnType != "" {
		sig = returnType + " " + sig
	}

	return &models.Symbol{
		ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(startLine)),
		Name:          name,
		QualifiedName: name,
		Kind:          models.SymbolMethod,
		FilePath:      filePath,
		StartLine:     startLine,
		EndLine:       endLine,
		Language:      "java",
		Visibility:    visibility,
		IsStatic:      isStatic,
		IsAsync:       isAsync,
		IsAbstract:    isAbstract,
		IsExported:    visibility == "public",
		Signature:     sig,
	}
}

func (p *JavaParser) extractFieldSymbol(node *sitter.Node, content []byte, filePath string, classID string) *models.Symbol {
	childCount := node.NamedChildCount()
	var name string
	var fieldType string
	var modifiers []string

	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		switch child.Type() {
		case "variable_declarator":
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				sub := child.NamedChild(int(j))
				if sub.Type() == "identifier" {
					name = sub.Content(content)
					break
				}
			}
		case "type_identifier", "primitive_type":
			if fieldType == "" {
				fieldType = child.Content(content)
			}
		case "modifiers":
			modifiers = extractModifiers(child, content)
		}
	}

	if name == "" {
		return nil
	}

	startLine := int(node.StartPoint().Row) + 1
	visibility := "package"
	isStatic := false
	for _, mod := range modifiers {
		switch mod {
		case "public":
			visibility = "public"
		case "private":
			visibility = "private"
		case "protected":
			visibility = "protected"
		case "static":
			isStatic = true
		}
	}

	kind := models.SymbolField
	if isStatic {
		kind = models.SymbolProperty
	}

	return &models.Symbol{
		ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(startLine)),
		Name:          name,
		QualifiedName: name,
		Kind:          kind,
		FilePath:      filePath,
		StartLine:     startLine,
		EndLine:       startLine,
		Language:      "java",
		Visibility:    visibility,
		IsStatic:      isStatic,
		IsExported:    visibility == "public",
		Signature:     fieldType,
	}
}

func (p *JavaParser) extractClassEdges(node *sitter.Node, content []byte, filePath string, classSym *models.Symbol) ([]*models.Edge, []*models.UnresolvedRef) {
	var edges []*models.Edge
	var refs []*models.UnresolvedRef

	childCount := node.NamedChildCount()
	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		switch child.Type() {
		case "superclass":
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				sc := child.NamedChild(int(j))
				if sc.Type() == "type_identifier" {
					targetName := sc.Content(content)
					targetID := hashID(filePath + "::" + targetName + ":0")
					edges = append(edges, &models.Edge{
						ID:         hashID(classSym.ID + "_extends_" + targetName),
						SourceID:   classSym.ID,
						TargetID:   targetID,
						Type:       models.EdgeExtends,
						Provenance: "tree-sitter",
						FilePath:   filePath,
						StartLine:  int(sc.StartPoint().Row) + 1,
					})
					refs = append(refs, &models.UnresolvedRef{
						ID:         models.NewID(),
						FilePath:   filePath,
						Line:        int(sc.StartPoint().Row) + 1,
						SymbolName: targetName,
						Context:    "extends",
					})
				}
			}
		case "super_interfaces":
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				iface := child.NamedChild(int(j))
				if iface.Type() == "type_identifier" {
					ifaceName := iface.Content(content)
					targetID := hashID(filePath + "::" + ifaceName + ":0")
					edges = append(edges, &models.Edge{
						ID:         hashID(classSym.ID + "_implements_" + ifaceName),
						SourceID:   classSym.ID,
						TargetID:   targetID,
						Type:       models.EdgeImplements,
						Provenance: "tree-sitter",
						FilePath:   filePath,
						StartLine:  int(iface.StartPoint().Row) + 1,
					})
					refs = append(refs, &models.UnresolvedRef{
						ID:         models.NewID(),
						FilePath:   filePath,
						Line:        int(iface.StartPoint().Row) + 1,
						SymbolName: ifaceName,
						Context:    "implements",
					})
				}
			}
		}
	}

	return edges, refs
}

func (p *JavaParser) extractInterfaceEdges(node *sitter.Node, content []byte, filePath string, ifaceSym *models.Symbol) ([]*models.Edge, []*models.UnresolvedRef) {
	var refs []*models.UnresolvedRef

	childCount := node.NamedChildCount()
	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		if child.Type() == "extends_interfaces" {
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				ext := child.NamedChild(int(j))
				if ext.Type() == "type_identifier" {
					extName := ext.Content(content)
					refs = append(refs, &models.UnresolvedRef{
						ID:         models.NewID(),
						FilePath:   filePath,
						Line:        int(ext.StartPoint().Row) + 1,
						SymbolName: extName,
						Context:    "interface_extends",
					})
				}
			}
		}
	}

	return nil, refs
}

func (p *JavaParser) extractMethodEdges(node *sitter.Node, content []byte, filePath string, methodSym *models.Symbol) ([]*models.Edge, []*models.UnresolvedRef) {
	var edges []*models.Edge
	var refs []*models.UnresolvedRef

	visitor := func(n *sitter.Node) {
		switch n.Type() {
		case "method_invocation":
			objName := ""
			methodName := ""
			count := n.NamedChildCount()
			for i := uint32(0); i < count; i++ {
				child := n.NamedChild(int(i))
				if child.Type() == "identifier" && methodName == "" {
					methodName = child.Content(content)
				} else if child.Type() == "field_access" || child.Type() == "identifier" {
					objName = child.Content(content)
				}
			}
			if methodName != "" {
				callID := hashID(filePath + "::" + methodName + ":0")
				edges = append(edges, &models.Edge{
					ID:         models.NewID(),
					SourceID:   methodSym.ID,
					TargetID:   callID,
					Type:       models.EdgeCalls,
					Provenance: "tree-sitter",
					FilePath:   filePath,
					StartLine:  int(n.StartPoint().Row) + 1,
				})
				refs = append(refs, &models.UnresolvedRef{
					ID:          models.NewID(),
					FilePath:    filePath,
					Line:         int(n.StartPoint().Row) + 1,
					SymbolName:  methodName,
					ImportPath:  objName,
					Context:     "call",
				})
			}
		case "object_creation_expression":
			for i := uint32(0); i < n.NamedChildCount(); i++ {
				child := n.NamedChild(int(i))
				if child.Type() == "type_identifier" {
					typeName := child.Content(content)
					targetID := hashID(filePath + "::" + typeName + ":0")
					edges = append(edges, &models.Edge{
						ID:         models.NewID(),
						SourceID:   methodSym.ID,
						TargetID:   targetID,
						Type:       models.EdgeInstantiates,
						Provenance: "tree-sitter",
						FilePath:   filePath,
						StartLine:  int(n.StartPoint().Row) + 1,
					})
				}
			}
		case "type_identifier":
			if n.Parent() != nil {
				parentType := n.Parent().Type()
				if parentType == "local_variable_declaration" || parentType == "field_declaration" {
					typeName := n.Content(content)
					edges = append(edges, &models.Edge{
						ID:         models.NewID(),
						SourceID:   methodSym.ID,
						TargetID:   hashID(filePath + "::" + typeName + ":0"),
						Type:       models.EdgeTypeOf,
						Provenance: "tree-sitter",
						FilePath:   filePath,
						StartLine:  int(n.StartPoint().Row) + 1,
					})
				}
			}
		}
	}

	walkTree(node, visitor)
	return edges, refs
}

func (p *JavaParser) extractImport(node *sitter.Node, content []byte, filePath string) (*models.Edge, *models.UnresolvedRef) {
	importText := node.Content(content)
	startLine := int(node.StartPoint().Row) + 1

	name := ""
	for i := uint32(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(int(i))
		if child.Type() == "scoped_identifier" || child.Type() == "identifier" {
			name = child.Content(content)
			break
		}
	}
	if name == "" {
		name = strings.TrimPrefix(importText, "import ")
		name = strings.TrimSuffix(name, ";")
		name = strings.TrimSpace(name)
	}

	return nil, &models.UnresolvedRef{
		ID:         models.NewID(),
		FilePath:   filePath,
		Line:        startLine,
		SymbolName: name,
		ImportPath: name,
		Context:     "import",
	}
}

func extractModifiers(node *sitter.Node, content []byte) []string {
	var mods []string
	for i := uint32(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(int(i))
		if child.Type() == "marker_annotation" || child.Type() == "annotation" {
			continue
		}
		mods = append(mods, child.Content(content))
	}
	return mods
}

func extractParameters(paramsNode *sitter.Node, content []byte) []string {
	var params []string
	for i := uint32(0); i < paramsNode.NamedChildCount(); i++ {
		child := paramsNode.NamedChild(int(i))
		if child.Type() == "formal_parameter" {
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				sub := child.NamedChild(int(j))
				if sub.Type() == "type_identifier" || sub.Type() == "primitive_type" {
					params = append(params, sub.Content(content))
					break
				}
			}
		}
	}
	return params
}

func walkTree(node *sitter.Node, fn func(*sitter.Node)) {
	fn(node)
	for i := uint32(0); i < node.NamedChildCount(); i++ {
		walkTree(node.NamedChild(int(i)), fn)
	}
}

func hashID(input string) string {
	h := sha256.Sum256([]byte(input))
	return fmt.Sprintf("%x", h[:16])
}
```

- [ ] **Step 3: Create languages/kotlin.go**

```go
package languages

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/weicheng/code-wiki/internal/models"
)

type KotlinParser struct{}

func init() {
	Register(&KotlinParser{})
}

func (p *KotlinParser) SupportedExtensions() []string {
	return []string{".kt", ".kts"}
}

var (
	kotlinClassRe = regexp.MustCompile(`(?m)(?:class|interface|object)\s+(\w+)`)
	kotlinFuncRe  = regexp.MustCompile(`(?m)fun\s+(?:<[^>]+>\s+)?(\w+)\s*\(`)
)

func (p *KotlinParser) ParseFile(filePath string, content []byte) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	text := string(content)
	lines := strings.Split(text, "\n")

	var symbols []*models.Symbol

	for _, match := range kotlinClassRe.FindAllStringSubmatchIndex(text, -1) {
		name := text[match[2]:match[3]]
		line := strings.Count(text[:match[0]], "\n") + 1
		symbols = append(symbols, &models.Symbol{
			ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(line)),
			Name:          name,
			QualifiedName: name,
			Kind:          models.SymbolClass,
			FilePath:      filePath,
			StartLine:     line,
			EndLine:       line,
			Language:      "kotlin",
		})
	}

	for _, match := range kotlinFuncRe.FindAllStringSubmatchIndex(text, -1) {
		name := text[match[2]:match[3]]
		line := strings.Count(text[:match[0]], "\n") + 1
		if name == "" {
			continue
		}
		endLine := line + min(len(lines)-line, 5)
		if endLine < line {
			endLine = line
		}
		symbols = append(symbols, &models.Symbol{
			ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(line)),
			Name:          name,
			QualifiedName: name,
			Kind:          models.SymbolMethod,
			FilePath:      filePath,
			StartLine:     line,
			EndLine:       endLine,
			Language:      "kotlin",
		})
	}

	return symbols, nil, nil, nil
}

func (p *KotlinParser) ParseDirectory(dirPath string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	var allSymbols []*models.Symbol
	var allEdges []*models.Edge
	var allRefs []*models.UnresolvedRef

	err := filepath.WalkDir(dirPath, func(path string, info os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		ext := filepath.Ext(path)
		if ext != ".kt" && ext != ".kts" {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read file %s: %w", path, err)
		}
		symbols, edges, refs, err := p.ParseFile(path, content)
		if err != nil {
			return nil
		}
		allSymbols = append(allSymbols, symbols...)
		allEdges = append(allEdges, edges...)
		allRefs = append(allRefs, refs...)
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return allSymbols, allEdges, allRefs, nil
}
```

- [ ] **Step 4: Build check**

Run: `cd backend && go build ./...`
Expected: parser.go still references old types — will be updated next

- [ ] **Step 5: Commit**

```bash
git add backend/internal/indexer/languages/
git commit -m "feat: LanguageParser interface, Java parser with edge extraction, Kotlin parser"
```

---

## Task 7: Refactor Indexer (Incremental, Worker Pool, Edge Saving)

**Files:**
- Modify: `backend/internal/indexer/indexer.go`
- Modify: `backend/internal/indexer/parser.go` — Remove old parser, keep as thin wrapper
- Modify: `backend/internal/indexer/watcher.go`

- [ ] **Step 1: Rewrite indexer.go with incremental indexing and worker pool**

```go
package indexer

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/weicheng/code-wiki/internal/indexer/languages"
	"github.com/weicheng/code-wiki/internal/models"
	"gorm.io/gorm"
)

type IndexResult struct {
	SymbolCount int
	EdgeCount   int
	FileCount   int
	Duration    time.Duration
}

type Indexer struct {
	storeManager *GraphStoreManager
	gormDB       *gorm.DB
	workers      int
}

func NewIndexer(storeManager *GraphStoreManager, db *gorm.DB, workers int) *Indexer {
	if workers <= 0 {
		workers = 10
	}
	return &Indexer{
		storeManager: storeManager,
		gormDB:       db,
		workers:      workers,
	}
}

func (idx *Indexer) IndexRepository(repo *models.Repository) (*IndexResult, error) {
	start := time.Now()

	store, err := idx.storeManager.GetStore(repo.ID)
	if err != nil {
		return nil, fmt.Errorf("get graph store: %w", err)
	}

	files, err := idx.scanFiles(repo.Path)
	if err != nil {
		return nil, fmt.Errorf("scan files: %w", err)
	}

	changeSet, err := idx.computeChangeSet(store, repo.ID, files)
	if err != nil {
		return nil, fmt.Errorf("compute change set: %w", err)
	}

	allFiles := append(changeSet.NewFiles, changeSet.Modified...)

	if err := idx.deleteFiles(store, changeSet.Deleted); err != nil {
		slog.Error("delete removed files", "error", err)
	}

	allSymbols, allEdges, allRefs, err := idx.parseFiles(allFiles, repo.ID)
	if err != nil {
		return nil, fmt.Errorf("parse files: %w", err)
	}

	if err := store.InsertSymbols(allSymbols); err != nil {
		return nil, fmt.Errorf("insert symbols: %w", err)
	}
	if err := store.InsertEdges(allEdges); err != nil {
		return nil, fmt.Errorf("insert edges: %w", err)
	}
	if err := store.InsertUnresolvedRefs(allRefs); err != nil {
		slog.Error("insert unresolved refs", "error", err)
	}

	stats := models.RepoStats{
		SymbolCount: len(allSymbols),
		EdgeCount:   len(allEdges),
		FileCount:   len(allFiles),
	}
	statsJSON, _ := json.Marshal(stats)
	now := time.Now()
	idx.gormDB.Model(repo).Updates(map[string]interface{}{
		"status":       "indexed",
		"last_indexed": now,
		"stats":        string(statsJSON),
	})

	return &IndexResult{
		SymbolCount: len(allSymbols),
		EdgeCount:   len(allEdges),
		FileCount:   len(allFiles),
		Duration:    time.Since(start),
	}, nil
}

type ChangeSet struct {
	NewFiles  []string
	Modified []string
	Deleted  []string
}

func (idx *Indexer) computeChangeSet(store *GraphStore, repoID string, files []string) (*ChangeSet, error) {
	cs := &ChangeSet{}
	for _, f := range files {
		content, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(content))

		existing, err := store.GetFileByHash(repoID, hash)
		if err != nil || existing == nil {
			if _, statErr := os.Stat(f); statErr == nil {
				cs.NewFiles = append(cs.NewFiles, f)
			}
		}
	}
	cs.Modified = cs.NewFiles
	return cs, nil
}

func (idx *Indexer) deleteFiles(store *GraphStore, files []string) error {
	for _, f := range files {
		if err := store.DeleteByFilePath(f); err != nil {
			slog.Error("delete symbols", "file", f, "error", err)
		}
		if err := store.DeleteEdgesByFilePath(f); err != nil {
			slog.Error("delete edges", "file", f, "error", err)
		}
		if err := store.DeleteUnresolvedRefsByFile(f); err != nil {
			slog.Error("delete unresolved refs", "file", f, "error", err)
		}
	}
	return nil
}

func (idx *Indexer) parseFiles(files []string, repoID string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	var allSymbols []*models.Symbol
	var allEdges []*models.Edge
	var allRefs []*models.UnresolvedRef

	sem := make(chan struct{}, idx.workers)
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error

	for _, f := range files {
		parser, ok := languages.GetParser(f)
		if !ok {
			continue
		}
		content, err := os.ReadFile(f)
		if err != nil {
			continue
		}

		wg.Add(1)
		go func(filePath string, fileContent []byte, p languages.LanguageParser) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			symbols, edges, refs, err := p.ParseFile(filePath, fileContent)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}

			for _, s := range symbols {
				s.RepoID = repoID
			}
			for _, e := range edges {
				e.RepoID = repoID
			}
			for _, r := range refs {
				r.RepoID = repoID
			}

			mu.Lock()
			allSymbols = append(allSymbols, symbols...)
			allEdges = append(allEdges, edges...)
			allRefs = append(allRefs, refs...)
			mu.Unlock()
		}(f, content, parser)
	}
	wg.Wait()

	return allSymbols, allEdges, allRefs, firstErr
}

func (idx *Indexer) scanFiles(repoPath string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(repoPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "build" || name == "target" || name == ".gradle" || name == "vendor" {
				return fs.SkipDir
			}
			return nil
		}
		if _, ok := languages.GetParser(path); ok {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}
```

- [ ] **Step 2: Replace parser.go with thin wrapper that delegates to registry**

```go
package indexer

import (
	sitter "github.com/smacker/go-tree-sitter"
)

type Parser struct {
	langMap map[string]func(string) (*sitter.Parser, error)
}

func NewParser() *Parser {
	return &Parser{
		langMap: map[string]func(string) (*sitter.Parser, error){},
	}
}
```

This keeps the `Parser` type for backward compatibility with watcher.go but makes it a stub. The actual parsing now goes through `languages.GetParser()`.

- [ ] **Step 3: Fix watcher.go — use full path, use GraphStoreManager**

```go
package indexer

import (
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/weicheng/code-wiki/internal/indexer/languages"
	"github.com/weicheng/code-wiki/internal/models"
)

type Watcher struct {
	storeManager *GraphStoreManager
	repoPath     string
	repoID       string
	fsWatcher    *fsnotify.Watcher
	stopCh       chan struct{}
}

func NewWatcher(storeManager *GraphStoreManager, repoPath, repoID string) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create fs watcher: %w", err)
	}
	return &Watcher{
		storeManager: storeManager,
		repoPath:     repoPath,
		repoID:       repoID,
		fsWatcher:    fw,
		stopCh:       make(chan struct{}),
	}, nil
}

func (w *Watcher) Start() error {
	if err := w.fsWatcher.Add(w.repoPath); err != nil {
		return fmt.Errorf("watch repo path: %w", err)
	}
	err := filepath.WalkDir(w.repoPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "build" || d.Name() == ".gradle" {
				return filepath.SkipDir
			}
			return w.fsWatcher.Add(path)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk repo dir: %w", err)
	}

	go w.eventLoop()
	return nil
}

func (w *Watcher) eventLoop() {
	debounceInterval := 2 * time.Second
	ticker := time.NewTicker(debounceInterval)
	defer ticker.Stop()

	pending := make(map[string]bool)

	for {
		select {
		case <-w.stopCh:
			return
		case _, ok := <-w.fsWatcher.Events:
			if !ok {
				return
			}
		case <-ticker.C:
			if len(pending) == 0 {
				continue
			}
			files := make([]string, 0, len(pending))
			for f := range pending {
				files = append(files, f)
				delete(pending, f)
			}
			w.reindexFiles(files)
		case _, ok := <-w.fsWatcher.Errors:
			if !ok {
				return
			}
		}
	}
}

func (w *Watcher) reindexFiles(files []string) {
	store, err := w.storeManager.GetStore(w.repoID)
	if err != nil {
		slog.Error("get store for reindex", "error", err)
		return
	}

	for _, f := range files {
		if _, statErr := os.Stat(f); os.IsNotExist(statErr) {
			if delErr := store.DeleteByFilePath(f); delErr != nil {
				slog.Error("delete symbols for file", "file", f, "error", delErr)
			}
			if delErr := store.DeleteEdgesByFilePath(f); delErr != nil {
				slog.Error("delete edges for file", "file", f, "error", delErr)
			}
			continue
		}

		parser, ok := languages.GetParser(f)
		if !ok {
			continue
		}
		content, readErr := os.ReadFile(f)
		if readErr != nil {
			slog.Error("read file for reindex", "file", f, "error", readErr)
			continue
		}
		symbols, edges, refs, parseErr := parser.ParseFile(f, content)
		if parseErr != nil {
			slog.Error("parse file for reindex", "file", f, "error", parseErr)
			continue
		}

		if delErr := store.DeleteByFilePath(f); delErr != nil {
			slog.Error("delete old symbols", "file", f, "error", delErr)
		}
		if delErr := store.DeleteEdgesByFilePath(f); delErr != nil {
			slog.Error("delete old edges", "file", f, "error", delErr)
		}

		for _, s := range symbols {
			s.RepoID = w.repoID
		}
		for _, e := range edges {
			e.RepoID = w.repoID
		}
		for _, r := range refs {
			r.RepoID = w.repoID
		}

		if len(symbols) > 0 {
			if insErr := store.InsertSymbols(symbols); insErr != nil {
				slog.Error("insert symbols", "file", f, "error", insErr)
			}
		}
		if len(edges) > 0 {
			if insErr := store.InsertEdges(edges); insErr != nil {
				slog.Error("insert edges", "file", f, "error", insErr)
			}
		}
		if len(refs) > 0 {
			if insErr := store.InsertUnresolvedRefs(refs); insErr != nil {
				slog.Error("insert unresolved refs", "file", f, "error", insErr)
			}
		}
	}
}

func (w *Watcher) Stop() {
	close(w.stopCh)
	w.fsWatcher.Close()
}
```

- [ ] **Step 4: Build check**

Run: `cd backend && go build ./...`
Expected: There will be compilation errors in callgraph/service.go and handlers. Fix by updating callgraph/service.go to use `*indexer.GraphStoreManager` instead of the factory function.

- [ ] **Step 5: Update callgraph/service.go to use GraphStoreManager**

```go
package callgraph

import (
	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

type Direction string

const (
	DirectionUp       Direction = "upstream"
	DirectionDown     Direction = "downstream"
	DirectionBoth     Direction = "both"
)

type CallGraphNode struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	FilePath  string `json:"file_path"`
	StartLine int    `json:"start_line"`
}

type CallGraphEdge struct {
	FromID   string `json:"from_id"`
	ToID     string `json:"to_id"`
	EdgeType string `json:"edge_type"`
}

type CallGraph struct {
	Nodes []CallGraphNode `json:"nodes"`
	Edges []CallGraphEdge  `json:"edges"`
}

type Service struct {
	storeManager *indexer.GraphStoreManager
}

func NewService(storeManager *indexer.GraphStoreManager) *Service {
	return &Service{storeManager: storeManager}
}

func (s *Service) GetCallGraph(repoID, symbolID string, direction Direction, depth int) (*CallGraph, error) {
	store, err := s.storeManager.GetStore(repoID)
	if err != nil {
		return nil, err
	}

	startSym, err := store.GetSymbolByID(symbolID)
	if err != nil {
		return nil, err
	}
	if startSym == nil {
		return &CallGraph{}, nil
	}

	visited := map[string]bool{symbolID: true}
	nodes := []CallGraphNode{
		{ID: startSym.ID, Name: startSym.QualifiedName, Kind: string(startSym.Kind), FilePath: startSym.FilePath, StartLine: startSym.StartLine},
	}
	var edges []CallGraphEdge

	var traverse func(id string, currentDepth int)
	traverse = func(id string, currentDepth int) {
		if currentDepth >= depth {
			return
		}

		var related []*models.Symbol
		var err error

		if direction == DirectionDown || direction == DirectionBoth {
			related, err = store.GetCallees(id, 100)
			if err == nil {
				for _, sym := range related {
					if !visited[sym.ID] {
						visited[sym.ID] = true
						nodes = append(nodes, CallGraphNode{
							ID: sym.ID, Name: sym.QualifiedName, Kind: string(sym.Kind),
							FilePath: sym.FilePath, StartLine: sym.StartLine,
						})
						edges = append(edges, CallGraphEdge{FromID: id, ToID: sym.ID, EdgeType: "calls"})
						traverse(sym.ID, currentDepth+1)
					}
				}
			}
		}

		if direction == DirectionUp || direction == DirectionBoth {
			related, err = store.GetCallers(id, 100)
			if err == nil {
				for _, sym := range related {
					if !visited[sym.ID] {
						visited[sym.ID] = true
						nodes = append(nodes, CallGraphNode{
							ID: sym.ID, Name: sym.QualifiedName, Kind: string(sym.Kind),
							FilePath: sym.FilePath, StartLine: sym.StartLine,
						})
						edges = append(edges, CallGraphEdge{FromID: sym.ID, ToID: id, EdgeType: "calls"})
						traverse(sym.ID, currentDepth+1)
					}
				}
			}
		}
	}

	traverse(symbolID, 0)
	return &CallGraph{Nodes: nodes, Edges: edges}, nil
}
```

- [ ] **Step 6: Update callgraph/handler.go — fix path param naming**

```go
package callgraph

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetCallGraph(c *gin.Context) {
	repoID := c.Query("repo_id")
	if repoID == "" {
		repoID = "default"
	}
	symbolID := c.Param("symbolId")
	if symbolID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "symbol_id is required"})
		return
	}

	direction := DirectionBoth
	if d := c.Query("direction"); d != "" {
		direction = Direction(d)
	}

	depth := 3
	if d := c.Query("depth"); d != "" {
		if val, err := strconv.Atoi(d); err == nil && val > 0 && val <= 10 {
			depth = val
		}
	}

	result, err := h.service.GetCallGraph(repoID, symbolID, direction, depth)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get call graph"})
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/callgraph/:symbolId", h.GetCallGraph)
}
```

- [ ] **Step 7: Build check**

Run: `cd backend && go build ./...`

- [ ] **Step 8: Commit**

```bash
git add -A backend/internal/indexer/ backend/internal/callgraph/
git commit -m "feat: incremental indexing with worker pool, LanguageParser registry, fixed watcher"
```

---

## Task 8: Reference Resolution Layer

**Files:**
- Create: `backend/internal/resolution/resolver.go`
- Create: `backend/internal/resolution/import_resolver.go`
- Create: `backend/internal/resolution/name_matcher.go`
- Create: `backend/internal/resolution/framework_resolver.go`

- [ ] **Step 1: Create resolution/resolver.go**

```go
package resolution

import (
	"log/slog"

	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

type Resolver struct {
	importResolver    *ImportResolver
	frameworkResolver *FrameworkResolver
	nameMatcher       *NameMatcher
}

func NewResolver(store *indexer.GraphStore) *Resolver {
	return &Resolver{
		importResolver:    NewImportResolver(store),
		frameworkResolver: NewFrameworkResolver(),
		nameMatcher:       NewNameMatcher(store),
	}
}

type ResolveResult struct {
	Resolved   int
	Unresolved int
	Errors     []error
}

func (r *Resolver) ResolveAll(repoID string) (*ResolveResult, error) {
	refs, err := r.importResolver.store.GetUnresolvedRefs(repoID)
	if err != nil {
		return nil, err
	}

	result := &ResolveResult{}
	var stillUnresolved []*models.UnresolvedRef

	for _, ref := range refs {
		resolved := false

		if ref.ImportPath != "" {
			sym, err := r.importResolver.Resolve(repoID, ref.ImportPath, ref.SymbolName)
			if err == nil && sym != nil {
				edge := &models.Edge{
					ID:         models.NewID(),
					SourceID:   ref.ID,
					TargetID:   sym.ID,
					Type:       models.EdgeImports,
					Provenance: "heuristic",
					SynthesizedBy: "import_resolver",
					FilePath:   ref.FilePath,
					StartLine:  ref.Line,
					RepoID:     repoID,
				}
				if insErr := r.importResolver.store.InsertEdges([]*models.Edge{edge}); insErr != nil {
					slog.Error("insert resolved edge", "error", insErr)
				}
				resolved = true
				result.Resolved++
			}
		}

		if !resolved {
			matches, err := r.nameMatcher.Match(repoID, ref.SymbolName, ref.Context)
			if err == nil && len(matches) > 0 {
				best := matches[0]
				if best.Confidence >= 0.5 {
					edgeType := models.EdgeReferences
					if ref.Context == "call" {
						edgeType = models.EdgeCalls
					}
					edge := &models.Edge{
						ID:         models.NewID(),
						SourceID:   ref.ID,
						TargetID:   best.Symbol.ID,
						Type:       edgeType,
						Provenance: "heuristic",
						SynthesizedBy: "name_matcher",
						FilePath:   ref.FilePath,
						StartLine:  ref.Line,
						RepoID:     repoID,
					}
					if insErr := r.importResolver.store.InsertEdges([]*models.Edge{edge}); insErr != nil {
						slog.Error("insert name-resolved edge", "error", insErr)
					}
					resolved = true
					result.Resolved++
				}
			}
		}

		if resolved {
			r.importResolver.store.DeleteUnresolvedRefsByFile(ref.FilePath)
		} else {
			stillUnresolved = append(stillUnresolved, ref)
			result.Unresolved++
		}
	}

	slog.Info("reference resolution complete", "resolved", result.Resolved, "unresolved", result.Unresolved)
	return result, nil
}
```

- [ ] **Step 2: Create resolution/import_resolver.go**

```go
package resolution

import (
	"strings"

	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

type ImportResolver struct {
	store *indexer.GraphStore
}

func NewImportResolver(store *indexer.GraphStore) *ImportResolver {
	return &ImportResolver{store: store}
}

func (r *ImportResolver) Resolve(repoID, importPath, symbolName string) (*models.Symbol, error) {
	parts := strings.Split(importPath, ".")
	if len(parts) > 0 {
		lastPart := parts[len(parts)-1]
		if lastPart == symbolName || lastPart == "*" {
			qualifiedName := strings.Join(parts[:len(parts)-1], ".") + "::" + symbolName
			sym, err := r.store.GetSymbolByQualifiedName(qualifiedName)
			if err == nil && sym != nil {
				return sym, nil
			}
		}
	}

	symbols, err := r.store.Search(symbolName, 10, 0)
	if err != nil {
		return nil, err
	}
	for _, sym := range symbols {
		if sym.Name == symbolName && sym.RepoID == repoID {
			return sym, nil
		}
	}

	return nil, nil
}
```

- [ ] **Step 3: Create resolution/name_matcher.go**

```go
package resolution

import (
	"strings"

	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

type SymbolMatch struct {
	Symbol     *models.Symbol
	Confidence float64
	Method     string
}

type NameMatcher struct {
	store *indexer.GraphStore
}

func NewNameMatcher(store *indexer.GraphStore) *NameMatcher {
	return &NameMatcher{store: store}
}

func (m *NameMatcher) Match(repoID, symbolName, context string) ([]*SymbolMatch, error) {
	var matches []*SymbolMatch

	symbols, err := m.store.Search(symbolName, 20, 0)
	if err != nil {
		return nil, err
	}

	for _, sym := range symbols {
		if sym.RepoID != repoID {
			continue
		}

		switch {
		case sym.Name == symbolName && sym.QualifiedName == symbolName:
			matches = append(matches, &SymbolMatch{
				Symbol:     sym,
				Confidence: 0.9,
				Method:     "exact",
			})
		case sym.Name == symbolName:
			matches = append(matches, &SymbolMatch{
				Symbol:     sym,
				Confidence: 0.6,
				Method:     "name_match",
			})
		case strings.Contains(strings.ToLower(sym.Name), strings.ToLower(symbolName)):
			matches = append(matches, &SymbolMatch{
				Symbol:     sym,
				Confidence: 0.3,
				Method:     "fuzzy",
			})
		}
	}

	return matches, nil
}
```

- [ ] **Step 4: Create resolution/framework_resolver.go**

```go
package resolution

type FrameworkDetector interface {
	Detect(repoPath string) (bool, float64)
	Resolve(ref interface{}, store interface{}) (interface{}, error)
}

type FrameworkResolver struct {
	detectors []FrameworkDetector
}

func NewFrameworkResolver() *FrameworkResolver {
	return &FrameworkResolver{
		detectors: []FrameworkDetector{},
	}
}
```

- [ ] **Step 5: Build check**

Run: `cd backend && go build ./...`

- [ ] **Step 6: Commit**

```bash
git add backend/internal/resolution/
git commit -m "feat: reference resolution layer — import resolver, name matcher, framework resolver interface"
```

---

## Task 9: API Updates (Search, Repository, Symbol, Task Handlers)

**Files:**
- Modify: `backend/internal/api/search_handler.go`
- Modify: `backend/internal/api/repository_handler.go`
- Create: `backend/internal/api/symbol_handler.go`
- Create: `backend/internal/api/task_handler.go`
- Create: `backend/internal/api/respond.go`

- [ ] **Step 1: Create api/respond.go**

```go
package api

import (
	"errors"

	"github.com/gin-gonic/gin"
	appErrors "github.com/weicheng/code-wiki/internal/errors"
	"log/slog"
)

func respondError(c *gin.Context, code int, err error) {
	if errors.Is(err, appErrors.ErrNotFound) {
		c.JSON(404, gin.H{"error": "resource not found"})
	} else if errors.Is(err, appErrors.ErrInvalidInput) {
		c.JSON(400, gin.H{"error": err.Error()})
	} else if errors.Is(err, appErrors.ErrAlreadyExists) {
		c.JSON(409, gin.H{"error": err.Error()})
	} else if errors.Is(err, appErrors.ErrUnauthorized) {
		c.JSON(401, gin.H{"error": "unauthorized"})
	} else {
		slog.Error("internal error", "error", err, "path", c.Request.URL.Path)
		c.JSON(500, gin.H{"error": "internal server error"})
	}
}
```

- [ ] **Step 2: Rewrite api/search_handler.go with FTS5, offset, GraphStoreManager**

```go
package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/indexer"
)

type SearchHandler struct {
	storeManager *indexer.GraphStoreManager
}

func NewSearchHandler(storeManager *indexer.GraphStoreManager) *SearchHandler {
	return &SearchHandler{storeManager: storeManager}
}

func (h *SearchHandler) Search(c *gin.Context) {
	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "q parameter is required"})
		return
	}

	repoID := c.Query("repo_id")
	if repoID == "" {
		repoID = "default"
	}

	limit := 20
	offset := 0
	if l := c.Query("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil && val > 0 && val <= 100 {
			limit = val
		}
	}
	if o := c.Query("offset"); o != "" {
		if val, err := strconv.Atoi(o); err == nil && val >= 0 {
			offset = val
		}
	}

	store, err := h.storeManager.GetStore(repoID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	results, err := store.Search(query, limit, offset)
	if err != nil {
		results, err = store.FuzzSearch(query, limit, offset)
	}
	if err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"results": results, "query": query, "offset": offset, "limit": limit})
}

func (h *SearchHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/search", h.Search)
}
```

- [ ] **Step 3: Rewrite api/repository_handler.go with async indexing and path validation**

```go
package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
	"gorm.io/gorm"
)

type RepositoryHandler struct {
	db            *gorm.DB
	indexer       *indexer.Indexer
	storeManager  *indexer.GraphStoreManager
}

func NewRepositoryHandler(db *gorm.DB, idx *indexer.Indexer, sm *indexer.GraphStoreManager) *RepositoryHandler {
	return &RepositoryHandler{db: db, indexer: idx, storeManager: sm}
}

var blockedPaths = []string{"/etc", "/usr", "/bin", "/sbin", "/var", "/tmp", "/root", "/proc", "/sys"}

func validateRepoPath(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for _, b := range blockedPaths {
		if strings.HasPrefix(abs, b) {
			return &os.PathError{Op: "validate", Path: abs, Err: filepath.ErrBadPattern}
		}
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return &os.PathError{Op: "validate", Path: abs, Err: filepath.ErrBadPattern}
	}
	return nil
}

type CreateRepoInput struct {
	Name     string `json:"name" binding:"required"`
	Path     string `json:"path" binding:"required"`
	URL      string `json:"url"`
	Branch   string `json:"branch"`
	Language string `json:"language"`
}

func (h *RepositoryHandler) List(c *gin.Context) {
	var repos []models.Repository
	if err := h.db.Find(&repos).Error; err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"repositories": repos})
}

func (h *RepositoryHandler) Create(c *gin.Context) {
	var input CreateRepoInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := validateRepoPath(input.Path); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid path: " + err.Error()})
		return
	}

	branch := input.Branch
	if branch == "" {
		branch = "main"
	}

	repo := &models.Repository{
		BaseModel: models.BaseModel{ID: models.NewID()},
		Name:      input.Name,
		Path:      input.Path,
		URL:       input.URL,
		Branch:    branch,
		Language:  input.Language,
		Status:    "pending",
	}

	if err := h.db.Create(repo).Error; err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	go func() {
		slog.Info("async indexing started", "repo_id", repo.ID, "path", repo.Path)
		_, err := h.indexer.IndexRepository(repo)
		if err != nil {
			slog.Error("async indexing failed", "repo_id", repo.ID, "error", err)
			h.db.Model(repo).Updates(map[string]interface{}{"status": "error"})
			return
		}
	}()

	c.JSON(http.StatusCreated, gin.H{"repository": repo, "status": "indexing"})
}

func (h *RepositoryHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var repo models.Repository
	if err := h.db.First(&repo, "id = ?", id).Error; err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"repository": repo})
}

func (h *RepositoryHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	var repo models.Repository
	if err := h.db.First(&repo, "id = ?", id).Error; err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	h.storeManager.RemoveStore(id)
	os.Remove(filepath.Join("./data/repos", id+".db"))

	if err := h.db.Delete(&repo).Error; err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "repository deleted"})
}

func (h *RepositoryHandler) Index(c *gin.Context) {
	id := c.Param("id")
	var repo models.Repository
	if err := h.db.First(&repo, "id = ?", id).Error; err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	go func() {
		slog.Info("manual indexing started", "repo_id", repo.ID)
		h.db.Model(&repo).Update("status", "indexing")

		result, err := h.indexer.IndexRepository(&repo)
		if err != nil {
			slog.Error("indexing failed", "repo_id", repo.ID, "error", err)
			h.db.Model(&repo).Updates(map[string]interface{}{"status": "error"})
			return
		}

		stats := models.RepoStats{
			SymbolCount: result.SymbolCount,
			EdgeCount:   result.EdgeCount,
			FileCount:   result.FileCount,
		}
		statsJSON, _ := json.Marshal(stats)
		h.db.Model(&repo).Updates(map[string]interface{}{
			"status":       "indexed",
			"last_indexed": time.Now(),
			"stats":        string(statsJSON),
		})
	}()

	c.JSON(http.StatusOK, gin.H{"repository": repo, "status": "indexing"})
}

func (h *RepositoryHandler) RegisterRoutes(r *gin.RouterGroup) {
	repos := r.Group("/repos")
	repos.GET("", h.List)
	repos.POST("", h.Create)
	repos.GET("/:id", h.Get)
	repos.DELETE("/:id", h.Delete)
	repos.POST("/:id/index", h.Index)
}
```

- [ ] **Step 4: Create api/symbol_handler.go**

```go
package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/indexer"
)

type SymbolHandler struct {
	storeManager *indexer.GraphStoreManager
}

func NewSymbolHandler(sm *indexer.GraphStoreManager) *SymbolHandler {
	return &SymbolHandler{storeManager: sm}
}

func (h *SymbolHandler) GetSymbol(c *gin.Context) {
	repoID := c.Query("repo_id")
	if repoID == "" {
		repoID = "default"
	}
	id := c.Param("id")

	store, err := h.storeManager.GetStore(repoID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	sym, err := store.GetSymbolByID(id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"symbol": sym})
}

func (h *SymbolHandler) GetCallers(c *gin.Context) {
	repoID := c.Query("repo_id")
	if repoID == "" {
		repoID = "default"
	}
	id := c.Param("id")

	limit := 50
	if l := c.Query("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil && val > 0 && val <= 200 {
			limit = val
		}
	}

	store, err := h.storeManager.GetStore(repoID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	callers, err := store.GetCallers(id, limit)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"callers": callers})
}

func (h *SymbolHandler) GetCallees(c *gin.Context) {
	repoID := c.Query("repo_id")
	if repoID == "" {
		repoID = "default"
	}
	id := c.Param("id")

	limit := 50
	if l := c.Query("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil && val > 0 && val <= 200 {
			limit = val
		}
	}

	store, err := h.storeManager.GetStore(repoID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}

	callees, err := store.GetCallees(id, limit)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"callees": callees})
}

func (h *SymbolHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/symbols/:id", h.GetSymbol)
	r.GET("/symbols/:id/callers", h.GetCallers)
	r.GET("/symbols/:id/callees", h.GetCallees)
}
```

- [ ] **Step 5: Update router.go to wire all new handlers**

Modify `NewRouter` in `router.go` to include all new routes:

```go
package api

import (
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/ai"
	"github.com/weicheng/code-wiki/internal/auth"
	"github.com/weicheng/code-wiki/internal/callgraph"
	"github.com/weicheng/code-wiki/internal/config"
	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/middleware"
	"gorm.io/gorm"
)

func NewRouter(
	authService *auth.Service,
	db *gorm.DB,
	storeManager *indexer.GraphStoreManager,
	aiService *ai.Service,
	cfg *config.Config,
	idx *indexer.Indexer,
) *gin.Engine {
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Split(cfg.AllowedOrigins, ","),
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	api := r.Group("/api/v1")

	auth.NewHandler(authService).RegisterRoutes(api)

	protected := api.Group("")
	protected.Use(middleware.AuthMiddleware(authService))
	{
		repoHandler := NewRepositoryHandler(db, idx, storeManager)
		repoHandler.RegisterRoutes(protected)

		NewSearchHandler(storeManager).RegisterRoutes(protected)

		callgraphService := callgraph.NewService(storeManager)
		callgraph.NewHandler(callgraphService).RegisterRoutes(protected)

		NewSymbolHandler(storeManager).RegisterRoutes(protected)

		ai.NewHandler(aiService).RegisterRoutes(protected)
	}

	return r
}
```

- [ ] **Step 6: Build check**

Run: `cd backend && go build ./...`
Expected: Errors in `cli.go` and `main.go` — these will be fixed in Task 10.

- [ ] **Step 7: Commit**

```bash
git add backend/internal/api/
git commit -m "feat: new API handlers — symbol, search with FTS5, async indexing, path validation"
```

---

## Task 10: CLI + Graceful Shutdown + Final Wiring

**Files:**
- Modify: `backend/internal/cli/cli.go`
- Modify: `backend/cmd/code-wiki/main.go`
- Modify: `backend/internal/middleware/auth.go`
- Modify: `backend/internal/auth/handler.go`
- Modify: `backend/internal/repository/db.go`
- Modify: `backend/internal/ai/handler.go`

- [ ] **Step 1: Rewrite cli.go with graceful shutdown, slog, GraphStoreManager**

```go
package cli

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/weicheng/code-wiki/internal/ai"
	"github.com/weicheng/code-wiki/internal/api"
	"github.com/weicheng/code-wiki/internal/auth"
	"github.com/weicheng/code-wiki/internal/config"
	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
	"github.com/weicheng/code-wiki/internal/repository"
)

func RunServer(cfg *config.Config) {
	db, err := repository.NewDB(cfg)
	if err != nil {
		slog.Error("failed to connect database", "error", err)
		os.Exit(1)
	}

	authService := auth.NewService(db, cfg.JWTSecret)

	storeManager := indexer.NewGraphStoreManager(cfg.DataDir)

	aiService := ai.NewService(ai.Config{
		Provider:  ai.Provider(cfg.AIProvider),
		APIKey:    cfg.AIAPIKey,
		Model:     cfg.AIModel,
		BaseURL:   cfg.AIBaseURL,
		MaxTokens: cfg.AIMaxTokens,
	})

	idx := indexer.NewIndexer(storeManager, db, cfg.IndexWorkers)

	router := api.NewRouter(authService, db, storeManager, aiService, cfg, idx)

	addr := ":" + cfg.Port
	srv := &http.Server{Addr: addr, Handler: router}

	go func() {
		slog.Info("code-wiki server starting", "addr", addr, "database", cfg.DBPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*syscall.Timeval{}.Sec)
	defer cancel()
	_ = ctx

	if err := srv.Shutdown(context.Background()); err != nil {
		slog.Error("server forced shutdown", "error", err)
	}

	storeManager.CloseAll()
	slog.Info("server exited")
}

func RunInit(repoPath string, cfg *config.Config) {
	absPath, err := filepath.Abs(repoPath)
	if err != nil {
		slog.Error("failed to resolve path", "error", err)
		os.Exit(1)
	}

	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		slog.Error("path does not exist", "path", absPath)
		os.Exit(1)
	}

	repoName := filepath.Base(absPath)
	repoID := models.NewID()

	slog.Info("indexing repository", "path", absPath, "name", repoName, "id", repoID)

	db, err := repository.NewDB(cfg)
	if err != nil {
		slog.Error("failed to connect database", "error", err)
		os.Exit(1)
	}

	repo := &models.Repository{
		BaseModel: models.BaseModel{ID: repoID},
		Name:      repoName,
		Path:      absPath,
		Status:    "indexing",
	}
	if err := db.Create(repo).Error; err != nil {
		slog.Error("failed to create repository record", "error", err)
		os.Exit(1)
	}

	storeManager := indexer.NewGraphStoreManager(cfg.DataDir)
	idx := indexer.NewIndexer(storeManager, db, cfg.IndexWorkers)

	result, err := idx.IndexRepository(repo)
	if err != nil {
		db.Model(repo).Updates(map[string]interface{}{"status": "error"})
		slog.Error("failed to index repository", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nIndexing complete!\n")
	fmt.Printf("  Symbols: %d\n", result.SymbolCount)
	fmt.Printf("  Edges:   %d\n", result.EdgeCount)
	fmt.Printf("  Files:   %d\n", result.FileCount)
	fmt.Printf("  Time:    %v\n", result.Duration)
	fmt.Printf("  Repo ID: %s\n", repoID)
	fmt.Printf("\nUse this ID to query:\n")
	fmt.Printf("  search:    GET /api/v1/search?q=MyClass&repo_id=%s\n", repoID)
	fmt.Printf("  callgraph: GET /api/v1/callgraph/SomeSymbol?repo_id=%s\n", repoID)
}
```

- [ ] **Step 2: Rewrite main.go with slog**

```go
package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/weicheng/code-wiki/internal/cli"
	"github.com/weicheng/code-wiki/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "server":
		cli.RunServer(cfg)
	case "init":
		repoPath := ""
		for i := 2; i < len(os.Args); i++ {
			if os.Args[i] == "-i" || os.Args[i] == "--input" {
				if i+1 < len(os.Args) {
					repoPath = os.Args[i+1]
					i++
				}
			}
		}
		if repoPath == "" {
			slog.Error("-i flag is required")
			fmt.Fprintln(os.Stderr, "Usage: code-wiki init -i <repo_path>")
			os.Exit(1)
		}
		cli.RunInit(repoPath, cfg)
	case "help", "--help", "-h":
		printUsage()
	default:
		slog.Error("unknown command", "command", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`code-wiki - Code knowledge base and documentation generator

Usage:
  code-wiki <command> [flags]

Commands:
  server    Start the HTTP API server
  init      Parse a local repository and index its symbols

Flags for 'init':
  -i, --input <path>   Path to the local repository (required)

Examples:
  code-wiki server                     Start the API server on :8080
  PORT=3000 code-wiki server            Start on a custom port
  code-wiki init -i /path/to/project   Index a repository

Environment Variables:
  PORT           Server port (default: 8080)
  DB_PATH        SQLite database path (default: ./data/codewiki.db)
  JWT_SECRET     Secret for JWT tokens (required)
  AI_PROVIDER    AI provider: openai or anthropic (default: openai)
  AI_API_KEY     AI provider API key
  AI_MODEL       AI model name (default: gpt-4o-mini)
  AI_BASE_URL    AI provider base URL
  ALLOWED_ORIGINS  CORS origins (default: http://localhost:3000,http://localhost:5173)
  DATA_DIR       Data directory (default: ./data)
  INDEX_WORKERS  Number of parallel index workers (default: 10)`)
}
```

- [ ] **Step 3: Update repository/db.go — add IndexTask migration, configurable log level**

```go
package repository

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/weicheng/code-wiki/internal/config"
	"github.com/weicheng/code-wiki/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func NewDB(cfg *config.Config) (*gorm.DB, error) {
	dir := filepath.Dir(cfg.DBPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	logLevel := logger.WarnLevel
	if os.Getenv("DB_LOG_LEVEL") == "info" {
		logLevel = logger.InfoLevel
	}

	db, err := gorm.Open(sqlite.Open(cfg.DBPath), &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	if err := db.AutoMigrate(&models.User{}, &models.Repository{}, &models.IndexTask{}); err != nil {
		return nil, fmt.Errorf("failed to migrate: %w", err)
	}

	slog.Info("database connected", "path", cfg.DBPath)
	return db, nil
}
```

- [ ] **Step 4: Update middleware/auth.go — use slog**

The existing auth.go is fine in structure, just needs minor cleanups. Verify it compiles with the new auth.Service signature (now requires jwtSecret param).

- [ ] **Step 5: Fix auth/handler.go — add golang.org/x/crypto/bcrypt dependency**

The handler.go should remain mostly the same since it calls `auth.Service.Register` and `auth.Service.Login`. The new `auth.Service` now uses bcrypt internally, but the handler interface hasn't changed.

- [ ] **Step 6: Update ai/handler.go — add request body size limit**

```go
package ai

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

func (h *Handler) Explain(c *gin.Context) {
	var req ExplainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.service.Explain(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "explanation failed"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) Summarize(c *gin.Context) {
	var req SummarizeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.service.Summarize(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "summarization failed"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) Answer(c *gin.Context) {
	var req QuestionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.service.Answer(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "question answering failed"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	ai := r.Group("/ai")
	ai.POST("/explain", h.Explain)
	ai.POST("/summarize", h.Summarize)
	ai.POST("/question", h.Answer)
}
```

- [ ] **Step 7: Add golang.org/x/crypto dependency**

Run: `cd backend && go get golang.org/x/crypto/bcrypt`

- [ ] **Step 8: Build and fix all compilation errors**

Run: `cd backend && go build ./...`

There will be compilation errors from the signature changes. Fix each one:
- `cli.go` `RunServer` and `RunInit` need to use the new signatures
- `router.go` needs `*indexer.GraphStoreManager` instead of factory function
- All handler constructors need updated arguments

- [ ] **Step 9: Commit**

```bash
git add -A backend/
git commit -m "feat: CLI with graceful shutdown, slog logging, final API wiring"
```

---

## Task 11: Add bcrypt Dependency and go.mod Cleanup

**Files:**
- Modify: `backend/go.mod`

- [ ] **Step 1: Run go mod tidy**

```bash
cd backend && go get golang.org/x/crypto && go mod tidy
```

- [ ] **Step 2: Remove postgres driver from go.mod**

Manually edit `go.mod` to remove the `gorm.io/driver/postgres` line, then run `go mod tidy` again.

- [ ] **Step 3: Verify build**

Run: `cd backend && go build ./...`
Expected: Build succeeds with no errors

- [ ] **Step 4: Commit**

```bash
git add backend/go.mod backend/go.sum
git commit -m "chore: add bcrypt dependency, remove postgres driver, go mod tidy"
```

---

## Task 12: Fix and Extend Tests

**Files:**
- Modify: `backend/internal/indexer/graphstore_test.go`
- Modify: `backend/internal/indexer/parser_test.go`
- Modify: `backend/internal/api/integration_test.go`
- Modify: `backend/internal/api/router_test.go`
- Modify: `backend/internal/callgraph/service_test.go`
- Create: `backend/internal/indexer/languages/java_test.go`
- Create: `backend/internal/resolution/resolver_test.go`

- [ ] **Step 1: Fix graphstore_test.go for new schema**

Update all tests to use `models.Symbol` instead of `indexer.Symbol`, and update field names. Also add tests for new methods.

- [ ] **Step 2: Fix parser_test.go for new types**

Update `TestParser_ParseFile_JavaClass` to use `languages.GetParser` and `models.Symbol`.

- [ ] **Step 3: Fix integration_test.go for new signatures**

Update `NewSearchHandler` to take `*GraphStoreManager`.

- [ ] **Step 4: Fix router_test.go**

Update to test the real router with proper mock dependencies.

- [ ] **Step 5: Fix callgraph/service_test.go**

Update to use `GraphStoreManager` instead of factory function.

- [ ] **Step 6: Create languages/java_test.go**

Test Java parser edge extraction — classes, methods, calls, extends, implements.

- [ ] **Step 7: Create resolution/resolver_test.go**

Test import resolution and name matching.

- [ ] **Step 8: Run all tests**

Run: `cd backend && go test ./...`

- [ ] **Step 9: Commit**

```bash
git add -A backend/
git commit -m "test: fix and extend tests for new schema, LanguageParser, and resolver"
```

---

## Task 13: Docker and Final Verification

**Files:**
- Modify: `backend/Dockerfile` (already done in Task 1, verify)

- [ ] **Step 1: Verify Dockerfile content matches Task 1**

- [ ] **Step 2: Run full build**

```bash
cd backend && go build ./...
```

- [ ] **Step 3: Run all tests**

```bash
cd backend && go test ./...
```

- [ ] **Step 4: Verify no old symbol.go file exists**

```bash
ls backend/internal/indexer/symbol.go
```
Expected: File does not exist (was deleted in Task 5)

- [ ] **Step 5: Run vet**

```bash
cd backend && go vet ./...
```

- [ ] **Step 6: Final commit**

```bash
git add -A
git commit -m "chore: final verification and cleanup"
```