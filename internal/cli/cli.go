package cli

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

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

	select {}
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