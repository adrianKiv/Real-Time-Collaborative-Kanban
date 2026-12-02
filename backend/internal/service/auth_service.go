package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"kanban/internal/config"
	"kanban/internal/models"
	"kanban/internal/repository"
	"kanban/internal/utils"
)

var (
	ErrEmailExists         = errors.New("email is already registered")
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrUserNotFound        = errors.New("user not found")
	ErrInvalidRefreshToken = errors.New("invalid or expired refresh token")
)

// Session is what the auth endpoints hand out: a short-lived access token plus
// the rotating refresh token that keeps the session alive.
type Session struct {
	User         *models.User
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
}

type AuthService struct {
	users   repository.UserRepository
	refresh repository.RefreshTokenRepository
	jwt     config.JWTConfig
	now     func() time.Time
}

func NewAuthService(users repository.UserRepository, refresh repository.RefreshTokenRepository, jwt config.JWTConfig) *AuthService {
	return &AuthService{users: users, refresh: refresh, jwt: jwt, now: time.Now}
}

// Register creates the user and returns a fresh session.
func (s *AuthService) Register(ctx context.Context, name, email, password, avatarURL string) (*Session, error) {
	email = normalizeEmail(email)

	if _, err := s.users.FindByEmail(ctx, email); err == nil {
		return nil, ErrEmailExists
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		Name:         strings.TrimSpace(name),
		Email:        email,
		PasswordHash: string(hash),
		AvatarURL:    strings.TrimSpace(avatarURL),
	}

	if err := s.users.Create(ctx, user); err != nil {
		return nil, err
	}

	return s.issue(ctx, user)
}

// Login verifies credentials and returns a fresh session.
func (s *AuthService) Login(ctx context.Context, email, password string) (*Session, error) {
	user, err := s.users.FindByEmail(ctx, normalizeEmail(email))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	return s.issue(ctx, user)
}

// Refresh rotates a refresh token: the presented token is revoked and a new
// pair is issued. Replaying an already-revoked token kills every session of
// that user, because it means the chain leaked.
func (s *AuthService) Refresh(ctx context.Context, raw string) (*Session, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrInvalidRefreshToken
	}

	stored, err := s.refresh.FindByHash(ctx, hashToken(raw))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInvalidRefreshToken
		}
		return nil, err
	}

	now := s.now().UTC()
	if stored.RevokedAt != nil {
		_ = s.refresh.RevokeAllForUser(ctx, stored.UserID, now)
		return nil, ErrInvalidRefreshToken
	}
	if !stored.ExpiresAt.After(now) {
		return nil, ErrInvalidRefreshToken
	}

	user, err := s.users.FindByID(ctx, stored.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInvalidRefreshToken
		}
		return nil, err
	}

	if err := s.refresh.Revoke(ctx, stored.ID); err != nil {
		return nil, err
	}

	return s.issue(ctx, user)
}

// Logout revokes the presented refresh token. Unknown tokens are accepted so
// the endpoint stays idempotent.
func (s *AuthService) Logout(ctx context.Context, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	stored, err := s.refresh.FindByHash(ctx, hashToken(raw))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return err
	}

	return s.refresh.Revoke(ctx, stored.ID)
}

// Profile returns the authenticated user.
func (s *AuthService) Profile(ctx context.Context, userID uint) (*models.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return user, nil
}

func (s *AuthService) issue(ctx context.Context, user *models.User) (*Session, error) {
	access, err := utils.GenerateToken(user.ID, s.jwt.Secret, s.jwt.TTL)
	if err != nil {
		return nil, err
	}

	raw, err := newRefreshToken()
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	stored := &models.RefreshToken{
		UserID:    user.ID,
		TokenHash: hashToken(raw),
		ExpiresAt: now.Add(s.jwt.RefreshTTL),
	}
	if err := s.refresh.Create(ctx, stored); err != nil {
		return nil, err
	}

	// Opportunistic housekeeping: revoked/expired rows never authenticate
	// anything again, so dropping them here keeps the table bounded.
	_ = s.refresh.DeleteExpired(ctx, now)

	return &Session{
		User:         user,
		AccessToken:  access,
		RefreshToken: raw,
		ExpiresIn:    int64(s.jwt.TTL.Seconds()),
	}, nil
}

// newRefreshToken returns 256 bits of entropy, URL-safe so it can travel in
// JSON without escaping.
func newRefreshToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
