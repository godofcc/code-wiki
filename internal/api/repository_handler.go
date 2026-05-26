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
	db           *gorm.DB
	indexer      *indexer.Indexer
	storeManager *indexer.GraphStoreManager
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
			return os.ErrPermission
		}
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return os.ErrNotExist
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