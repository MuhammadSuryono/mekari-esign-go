package kv

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"go.uber.org/zap"

	"mekari-esign/internal/infrastructure/database"
)

// Store provides the small key-value operations (including TTL and atomic SetNX)
// previously handled by Redis, backed by the app_kv SQLite table.
type Store struct {
	db     *database.Database
	logger *zap.Logger
}

func NewStore(db *database.Database, logger *zap.Logger) *Store {
	return &Store{db: db, logger: logger}
}

func toString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return fmt.Sprint(v)
	}
}

func nullExpiry(expiration time.Duration) sql.NullTime {
	if expiration <= 0 {
		return sql.NullTime{}
	}
	return sql.NullTime{Valid: true, Time: time.Now().UTC().Add(expiration)}
}

// Set stores a value with an optional TTL. expiration <= 0 means no expiry.
func (s *Store) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	query := `
		INSERT INTO app_kv (key, value, expires_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
			value = excluded.value,
			expires_at = excluded.expires_at
	`
	_, err := s.db.DB.ExecContext(ctx, query, key, toString(value), nullExpiry(expiration))
	if err != nil {
		return fmt.Errorf("failed to set key %q: %w", key, err)
	}
	return nil
}

// SetNX stores a value only when the key is absent or expired.
// It returns false when another caller already holds the key.
func (s *Store) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error) {
	now := time.Now().UTC()

	// The WHERE clause makes an upsert succeed only if the existing entry has expired.
	query := `
		INSERT INTO app_kv (key, value, expires_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
			value = excluded.value,
			expires_at = excluded.expires_at
		WHERE app_kv.expires_at IS NOT NULL AND app_kv.expires_at <= ?
	`
	result, err := s.db.DB.ExecContext(ctx, query, key, toString(value), nullExpiry(expiration), now)
	if err != nil {
		return false, fmt.Errorf("failed to acquire key %q: %w", key, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to check key %q: %w", key, err)
	}

	// Opportunistically clean up expired entries so the table does not grow unbounded.
	if _, err := s.db.DB.ExecContext(ctx, `DELETE FROM app_kv WHERE expires_at IS NOT NULL AND expires_at <= ?`, now); err != nil {
		s.logger.Warn("Failed to clean expired KV entries", zap.Error(err))
	}

	return affected == 1, nil
}

// Get returns sql.ErrNoRows when the key is missing or expired.
func (s *Store) Get(ctx context.Context, key string) (string, error) {
	var value string
	query := `SELECT value FROM app_kv WHERE key = ? AND (expires_at IS NULL OR expires_at > ?)`
	err := s.db.DB.QueryRowContext(ctx, query, key, time.Now().UTC()).Scan(&value)
	return value, err
}

// Del removes the given keys.
func (s *Store) Del(ctx context.Context, keys ...string) error {
	for _, key := range keys {
		if _, err := s.db.DB.ExecContext(ctx, `DELETE FROM app_kv WHERE key = ?`, key); err != nil {
			return fmt.Errorf("failed to delete key %q: %w", key, err)
		}
	}
	return nil
}

// Exists reports whether a non-expired entry exists for the key.
func (s *Store) Exists(ctx context.Context, key string) (bool, error) {
	var count int
	query := `SELECT COUNT(1) FROM app_kv WHERE key = ? AND (expires_at IS NULL OR expires_at > ?)`
	if err := s.db.DB.QueryRowContext(ctx, query, key, time.Now().UTC()).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}
