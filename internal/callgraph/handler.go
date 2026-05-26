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