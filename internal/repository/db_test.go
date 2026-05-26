package repository

import (
	"testing"

	"github.com/weicheng/code-wiki/internal/config"
)

func TestNewDB_ValidConfig(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Skip("config not available for test")
	}
	db, err := NewDB(cfg)
	if err != nil {
		t.Fatalf("NewDB() returned error: %v", err)
	}
	if db == nil {
		t.Fatal("NewDB() returned nil db")
	}
}
