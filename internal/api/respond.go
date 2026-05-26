package api

import (
	"errors"

	appErrors "github.com/weicheng/code-wiki/internal/errors"
	"github.com/gin-gonic/gin"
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