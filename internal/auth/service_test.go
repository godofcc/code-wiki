package auth

import (
	"path/filepath"
	"testing"

	"github.com/weicheng/code-wiki/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestService_Login_InvalidCredentials(t *testing.T) {
	db := setupTestDB(t)
	svc := NewService(db, "test-secret")
	_, err := svc.Login("wrong@example.com", "password")
	if err == nil {
		t.Fatal("expected error for invalid credentials")
	}
}

func TestService_Register_And_Login(t *testing.T) {
	db := setupTestDB(t)
	svc := NewService(db, "test-secret")

	user, err := svc.Register("test@example.com", "Test User", "password123")
	if err != nil {
		t.Fatalf("Register(): %v", err)
	}
	if user.Email != "test@example.com" {
		t.Errorf("expected email test@example.com, got %s", user.Email)
	}

	token, err := svc.Login("test@example.com", "password123")
	if err != nil {
		t.Fatalf("Login(): %v", err)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}
}

func TestService_Register_Duplicate(t *testing.T) {
	db := setupTestDB(t)
	svc := NewService(db, "test-secret")

	_, err := svc.Register("dup@example.com", "User1", "pass1")
	if err != nil {
		t.Fatalf("first Register(): %v", err)
	}
	_, err = svc.Register("dup@example.com", "User2", "pass2")
	if err != ErrUserExists {
		t.Fatalf("expected ErrUserExists, got %v", err)
	}
}