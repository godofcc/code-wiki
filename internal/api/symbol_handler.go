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