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