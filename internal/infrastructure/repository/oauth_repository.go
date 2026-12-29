package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"mekari-esign/internal/domain/entity"
	"mekari-esign/internal/domain/repository"
	"mekari-esign/internal/infrastructure/database"
)

type oauthRepository struct {
	db *database.Database
}

func NewOAuthRepository(db *database.Database) repository.OAuthRepository {
	return &oauthRepository{
		db: db,
	}
}

func (r *oauthRepository) FindByEmail(ctx context.Context, email string) (*entity.OAuthToken, error) {
	query := `
		SELECT id, email, code, access_token, refresh_token, token_type, expires_at, refresh_expires_at, created_at, updated_at
		FROM oauth_tokens
		WHERE email = ?
	`

	var token entity.OAuthToken
	var expiresAt sql.NullTime
	var refreshExpiresAt sql.NullTime

	err := r.db.DB.QueryRowContext(ctx, query, email).Scan(
		&token.ID,
		&token.Email,
		&token.Code,
		&token.AccessToken,
		&token.RefreshToken,
		&token.TokenType,
		&expiresAt,
		&refreshExpiresAt,
		&token.CreatedAt,
		&token.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil // Not found, return nil without error
	}
	if err != nil {
		return nil, fmt.Errorf("failed to find oauth token by email: %w", err)
	}

	if expiresAt.Valid {
		token.ExpiresAt = expiresAt.Time
	}
	if refreshExpiresAt.Valid {
		token.RefreshExpiresAt = refreshExpiresAt.Time
	}

	return &token, nil
}

func (r *oauthRepository) SaveCode(ctx context.Context, email, code string) error {
	query := `
		INSERT INTO oauth_tokens (email, code, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(email) DO UPDATE SET
			code = excluded.code,
			updated_at = excluded.updated_at
	`

	_, err := r.db.DB.ExecContext(ctx, query, email, code, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("failed to save oauth code: %w", err)
	}

	return nil
}

func (r *oauthRepository) UpdateTokens(ctx context.Context, email, accessToken, refreshToken, tokenType string, accessExpiresIn, refreshExpiresIn int64) error {
	now := time.Now().UTC()
	query := `
		UPDATE oauth_tokens
		SET access_token = ?, refresh_token = ?, token_type = ?, expires_at = ?, refresh_expires_at = ?, updated_at = ?
		WHERE email = ?
	`

	_, err := r.db.DB.ExecContext(ctx, query,
		accessToken,
		refreshToken,
		tokenType,
		now.Add(time.Duration(accessExpiresIn)*time.Second),
		now.Add(time.Duration(refreshExpiresIn)*time.Second),
		now,
		email,
	)
	if err != nil {
		return fmt.Errorf("failed to update oauth tokens: %w", err)
	}

	return nil
}

func (r *oauthRepository) InvalidateTokens(ctx context.Context, email string) error {
	query := `
		UPDATE oauth_tokens
		SET access_token = '', refresh_token = '', token_type = '', expires_at = NULL, refresh_expires_at = NULL, updated_at = ?
		WHERE email = ?
	`

	if _, err := r.db.DB.ExecContext(ctx, query, time.Now().UTC(), email); err != nil {
		return fmt.Errorf("failed to invalidate oauth tokens: %w", err)
	}
	return nil
}
