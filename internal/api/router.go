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