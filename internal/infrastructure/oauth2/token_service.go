package oauth2

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.uber.org/zap"

	"mekari-esign/internal/config"
	"mekari-esign/internal/domain/repository"
)

// TokenResponse represents the OAuth2 token response from Mekari
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"` // seconds
	RefreshToken string `json:"refresh_token"`
}

// TokenService handles OAuth2 token operations backed by the SQLite oauth_tokens table.
type TokenService interface {
	// ExchangeCode exchanges authorization code for access token
	ExchangeCode(ctx context.Context, email, code string) (*TokenResponse, error)

	// GetAccessToken retrieves a valid access token from the database, refreshes if expired
	GetAccessToken(ctx context.Context, email string) (string, error)

	// RefreshToken refreshes the access token using the stored refresh token
	RefreshToken(ctx context.Context, email string) (*TokenResponse, error)

	// InvalidateTokens removes tokens from the database (for logout or re-auth)
	InvalidateTokens(ctx context.Context, email string) error
}

type tokenService struct {
	config    *config.Config
	oauthRepo repository.OAuthRepository
	logger    *zap.Logger
	client    *http.Client
}

func NewTokenService(cfg *config.Config, oauthRepo repository.OAuthRepository, logger *zap.Logger) TokenService {
	return &tokenService{
		config:    cfg,
		oauthRepo: oauthRepo,
		logger:    logger,
		client: &http.Client{
			Timeout: cfg.Mekari.Timeout,
		},
	}
}

func (s *tokenService) refreshExpiresIn() int64 {
	days := s.config.OAuth.RefreshTokenAgeDays
	if days <= 0 {
		days = 30
	}
	return int64(days) * 24 * 60 * 60
}

func (s *tokenService) storeTokens(ctx context.Context, email string, tokenResp *TokenResponse) error {
	accessExpiresIn := int64(tokenResp.ExpiresIn) - 60 // safety margin
	if accessExpiresIn < 0 {
		accessExpiresIn = int64(tokenResp.ExpiresIn)
	}
	if err := s.oauthRepo.UpdateTokens(ctx, email, tokenResp.AccessToken, tokenResp.RefreshToken, tokenResp.TokenType, accessExpiresIn, s.refreshExpiresIn()); err != nil {
		return fmt.Errorf("failed to store tokens: %w", err)
	}

	s.logger.Debug("Tokens stored in database",
		zap.String("email", email),
		zap.Int64("access_token_expiry_sec", accessExpiresIn),
		zap.Int64("refresh_token_expiry_sec", s.refreshExpiresIn()),
	)
	return nil
}

func (s *tokenService) ExchangeCode(ctx context.Context, email, code string) (*TokenResponse, error) {
	s.logger.Info("Exchanging authorization code for tokens",
		zap.String("email", email),
	)

	reqBody := map[string]string{
		"client_id":     s.config.Mekari.OAuth2.ClientID,
		"client_secret": s.config.Mekari.OAuth2.ClientSecret,
		"grant_type":    "authorization_code",
		"code":          code,
	}

	tokenResp, err := s.requestToken(ctx, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange code: %w", err)
	}

	if err := s.storeTokens(ctx, email, tokenResp); err != nil {
		return nil, err
	}

	s.logger.Info("Successfully exchanged code for tokens",
		zap.String("email", email),
		zap.Int("expires_in", tokenResp.ExpiresIn),
	)

	return tokenResp, nil
}

func (s *tokenService) GetAccessToken(ctx context.Context, email string) (string, error) {
	oauthToken, err := s.oauthRepo.FindByEmail(ctx, email)
	if err == nil && oauthToken != nil && oauthToken.AccessToken != "" && oauthToken.ExpiresAt.After(time.Now().UTC()) {
		s.logger.Debug("Access token found in database", zap.String("email", email))
		return oauthToken.AccessToken, nil
	}

	s.logger.Info("Access token not found or expired, attempting to refresh",
		zap.String("email", email),
	)

	tokenResp, err := s.RefreshToken(ctx, email)
	if err == nil {
		return tokenResp.AccessToken, nil
	}

	s.logger.Info("Refresh token failed, attempting to exchange code",
		zap.String("email", email),
		zap.Error(err),
	)

	if oauthToken == nil {
		oauthToken, err = s.oauthRepo.FindByEmail(ctx, email)
		if err != nil {
			return "", fmt.Errorf("no valid token or code found for email %s: %w", email, err)
		}
	}
	if oauthToken == nil || oauthToken.Code == "" {
		return "", fmt.Errorf("no authorization code found for email %s, re-authorization required", email)
	}

	tokenResp, err = s.ExchangeCode(ctx, email, oauthToken.Code)
	if err != nil {
		return "", fmt.Errorf("failed to exchange code for new token: %w", err)
	}

	s.logger.Info("Successfully exchanged code for new access token",
		zap.String("email", email),
	)

	return tokenResp.AccessToken, nil
}

func (s *tokenService) RefreshToken(ctx context.Context, email string) (*TokenResponse, error) {
	oauthToken, err := s.oauthRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("failed to read oauth token: %w", err)
	}
	if oauthToken == nil || oauthToken.RefreshToken == "" {
		return nil, fmt.Errorf("refresh token not found, re-authorization required")
	}
	if !oauthToken.RefreshExpiresAt.IsZero() && !oauthToken.RefreshExpiresAt.After(time.Now().UTC()) {
		_ = s.InvalidateTokens(ctx, email)
		return nil, fmt.Errorf("refresh token expired, re-authorization required")
	}

	s.logger.Info("Refreshing access token", zap.String("email", email))

	reqBody := map[string]string{
		"client_id":     s.config.Mekari.OAuth2.ClientID,
		"client_secret": s.config.Mekari.OAuth2.ClientSecret,
		"grant_type":    "refresh_token",
		"refresh_token": oauthToken.RefreshToken,
	}

	tokenResp, err := s.requestToken(ctx, reqBody)
	if err != nil {
		// If refresh fails, invalidate tokens and require re-auth
		_ = s.InvalidateTokens(ctx, email)
		return nil, fmt.Errorf("failed to refresh token: %w", err)
	}

	if err := s.storeTokens(ctx, email, tokenResp); err != nil {
		return nil, err
	}

	s.logger.Info("Successfully refreshed tokens",
		zap.String("email", email),
		zap.Int("expires_in", tokenResp.ExpiresIn),
	)

	return tokenResp, nil
}

func (s *tokenService) InvalidateTokens(ctx context.Context, email string) error {
	if err := s.oauthRepo.InvalidateTokens(ctx, email); err != nil {
		return fmt.Errorf("failed to invalidate tokens: %w", err)
	}

	s.logger.Info("Tokens invalidated", zap.String("email", email))
	return nil
}

func (s *tokenService) requestToken(ctx context.Context, reqBody map[string]string) (*TokenResponse, error) {
	tokenURL := s.config.Mekari.SsoBaseURL + "/oauth2/token"

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// Log request
	s.logger.Info(">>> [OAUTH2-TOKEN-REQ]",
		zap.String("url", tokenURL),
		zap.String("code", reqBody["code"]),
		zap.String("client_id", reqBody["client_id"]),
		zap.String("client_secret", reqBody["client_secret"]),
		zap.String("grant_type", reqBody["grant_type"]),
	)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Log response
	s.logger.Info(">>> [OAUTH2-TOKEN-RESPONSE]",
		zap.Int("status", resp.StatusCode),
		zap.String("body", string(respBody)),
	)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token request failed: status=%d, body=%s", resp.StatusCode, string(respBody))
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(respBody, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal token response: %w", err)
	}

	return &tokenResp, nil
}
