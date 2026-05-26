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

	allSymbols, allEdges, allRefs, err := idx.parseFiles(files, repo.ID)
	if err != nil {
		return nil, fmt.Errorf("parse files: %w", err)
	}

	if err := store.InsertSymbols(allSymbols); err != nil {
		slog.Error("insert symbols", "error", err)
	}
	if err := store.InsertEdges(allEdges); err != nil {
		slog.Error("insert edges", "error", err)
	}
	if err := store.InsertUnresolvedRefs(allRefs); err != nil {
		slog.Error("insert unresolved refs", "error", err)
	}

	stats := models.RepoStats{
		SymbolCount: len(allSymbols),
		EdgeCount:   len(allEdges),
		FileCount:   len(allFilesSet(allSymbols)),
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
		FileCount:   len(allFilesSet(allSymbols)),
		Duration:    time.Since(start),
	}, nil
}

func allFilesSet(symbols []*models.Symbol) map[string]bool {
	s := make(map[string]bool)
	for _, sym := range symbols {
		s[sym.FilePath] = true
	}
	return s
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

func computeHash(data []byte) string {
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h)
}