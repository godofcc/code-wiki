package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

func TestSearchIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir := t.TempDir()
	storeManager := indexer.NewGraphStoreManager(tmpDir)
	store, err := storeManager.GetStore("default")
	if err != nil {
		t.Fatal(err)
	}

	sym := &models.Symbol{
		ID:        "sym-1",
		Name:      "onCreate",
		Kind:      models.SymbolMethod,
		FilePath:  "src/MainActivity.java",
		StartLine: 15,
		EndLine:   25,
	}
	store.InsertSymbols([]*models.Symbol{sym})

	handler := NewSearchHandler(storeManager)

	r := gin.New()
	r.GET("/api/v1/search", handler.Search)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/search?q=onCreate", nil)
	r.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var body map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &body)

	results, ok := body["results"].([]interface{})
	if !ok || len(results) == 0 {
		t.Fatal("expected at least one search result")
	}
}