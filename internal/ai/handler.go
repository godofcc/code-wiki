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

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	g := rg.Group("/ai")
	g.POST("/explain", h.Explain)
	g.POST("/summarize", h.Summarize)
	g.POST("/question", h.Answer)
}

func (h *Handler) Explain(c *gin.Context) {
	var req ExplainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	if req.Code == "" || req.SymbolName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "symbol_name and code are required"})
		return
	}
	if req.Language == "" {
		req.Language = "java"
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
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	if req.Code == "" || req.FilePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file_path and code are required"})
		return
	}
	if req.Language == "" {
		req.Language = "java"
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
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	if req.Question == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "question is required"})
		return
	}

	resp, err := h.service.Answer(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "question answering failed"})
		return
	}
	c.JSON(http.StatusOK, resp)
}