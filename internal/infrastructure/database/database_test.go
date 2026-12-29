package database_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"

	"mekari-esign/internal/config"
	"mekari-esign/internal/domain/entity"
	"mekari-esign/internal/infrastructure/database"
	"mekari-esign/internal/infrastructure/kv"
	"mekari-esign/internal/infrastructure/repository"
)

func newTestDB(t *testing.T) (*database.Database, *kv.Store) {
	t.Helper()
	db, err := database.NewDatabase(&config.Config{
		Database: config.DatabaseConfig{
			Driver: "sqlite",
			Path:   filepath.Join(t.TempDir(), "nested", "test.db"),
		},
	}, zap.NewNop())
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, kv.NewStore(db, zap.NewNop())
}

func TestOAuthRepositorySQLite(t *testing.T) {
	db, _ := newTestDB(t)
	repo := repository.NewOAuthRepository(db)
	ctx := context.Background()
	email := "user@example.com"

	if err := repo.SaveCode(ctx, email, "auth-code-1"); err != nil {
		t.Fatalf("SaveCode: %v", err)
	}
	// Upsert path
	if err := repo.SaveCode(ctx, email, "auth-code-2"); err != nil {
		t.Fatalf("SaveCode upsert: %v", err)
	}
	token, err := repo.FindByEmail(ctx, email)
	if err != nil || token == nil {
		t.Fatalf("FindByEmail: token=%v err=%v", token, err)
	}
	if token.Code != "auth-code-2" {
		t.Fatalf("expected updated code, got %q", token.Code)
	}

	if err := repo.UpdateTokens(ctx, email, "access", "refresh", "Bearer", 3600, 86400); err != nil {
		t.Fatalf("UpdateTokens: %v", err)
	}
	token, err = repo.FindByEmail(ctx, email)
	if err != nil || token == nil {
		t.Fatalf("FindByEmail after UpdateTokens: %v", err)
	}
	if token.AccessToken != "access" || token.RefreshToken != "refresh" || token.TokenType != "Bearer" {
		t.Fatalf("unexpected tokens: %+v", token)
	}
	if !token.ExpiresAt.After(time.Now().UTC()) || !token.RefreshExpiresAt.After(time.Now().UTC()) {
		t.Fatalf("expected future expiries, got %v / %v", token.ExpiresAt, token.RefreshExpiresAt)
	}

	if err := repo.InvalidateTokens(ctx, email); err != nil {
		t.Fatalf("InvalidateTokens: %v", err)
	}
	token, err = repo.FindByEmail(ctx, email)
	if err != nil || token == nil {
		t.Fatalf("FindByEmail after invalidate: %v", err)
	}
	if token.AccessToken != "" || token.RefreshToken != "" || !token.ExpiresAt.IsZero() {
		t.Fatalf("expected invalidated tokens, got %+v", token)
	}
}

func TestAPILogRepositorySQLite(t *testing.T) {
	db, _ := newTestDB(t)
	repo := repository.NewAPILogRepository(db, zap.NewNop())
	ctx := context.Background()

	logEntry := &entity.APILog{
		Endpoint:     "http://localhost:8080/webhook/mekari",
		InvoiceNo:    "INV-12345",
		EntryNo:      7,
		Method:       "POST",
		RequestBody:  `{"invoice_no":"INV-12345"}`,
		ResponseBody: `{"ok":true}`,
		StatusCode:   200,
		Duration:     42,
		Email:        "user@example.com",
		CreatedAt:    time.Now().UTC(),
		From:         "MEKARI",
		To:           "NAV",
	}
	if err := repo.Save(ctx, logEntry); err != nil {
		t.Fatalf("Save: %v", err)
	}

	byInvoice, err := repo.FindByInvoice(ctx, "INV-12345")
	if err != nil || len(byInvoice) != 1 {
		t.Fatalf("FindByInvoice: logs=%d err=%v", len(byInvoice), err)
	}
	got := byInvoice[0]
	if got.InvoiceNo != "INV-12345" || got.EntryNo != 7 || got.From != "MEKARI" || got.To != "NAV" {
		t.Fatalf("unexpected log fields: %+v", got)
	}

	all, err := repo.FindAll(ctx, 10)
	if err != nil || len(all) != 1 {
		t.Fatalf("FindAll: logs=%d err=%v", len(all), err)
	}
}

func TestKVStoreSQLite(t *testing.T) {
	_, store := newTestDB(t)
	ctx := context.Background()

	if err := store.Set(ctx, "key1", "value1", 0); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := store.Get(ctx, "key1")
	if err != nil || got != "value1" {
		t.Fatalf("Get: got=%q err=%v", got, err)
	}
	exists, err := store.Exists(ctx, "key1")
	if err != nil || !exists {
		t.Fatalf("Exists: %v %v", exists, err)
	}

	// SetNX on existing key must fail
	locked, err := store.SetNX(ctx, "key1", "other", 0)
	if err != nil || locked {
		t.Fatalf("SetNX on existing key: locked=%v err=%v", locked, err)
	}
	// SetNX on new key must succeed
	locked, err = store.SetNX(ctx, "lock", "1", 5*time.Minute)
	if err != nil || !locked {
		t.Fatalf("SetNX on new key: locked=%v err=%v", locked, err)
	}
	locked, err = store.SetNX(ctx, "lock", "1", 5*time.Minute)
	if err != nil || locked {
		t.Fatalf("second SetNX on lock: locked=%v err=%v", locked, err)
	}

	// Expired key should be invisible and re-acquirable via SetNX
	if err := store.Set(ctx, "ttl", "old", 20*time.Millisecond); err != nil {
		t.Fatalf("Set ttl: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	if _, err := store.Get(ctx, "ttl"); err == nil {
		t.Fatal("expected expired key to be missing")
	}
	locked, err = store.SetNX(ctx, "ttl", "new", time.Minute)
	if err != nil || !locked {
		t.Fatalf("SetNX on expired key: locked=%v err=%v", locked, err)
	}
	got, err = store.Get(ctx, "ttl")
	if err != nil || got != "new" {
		t.Fatalf("Get after re-acquire: got=%q err=%v", got, err)
	}

	if err := store.Del(ctx, "key1", "lock", "ttl"); err != nil {
		t.Fatalf("Del: %v", err)
	}
	exists, err = store.Exists(ctx, "key1")
	if err != nil || exists {
		t.Fatalf("Exists after Del: %v %v", exists, err)
	}
}
