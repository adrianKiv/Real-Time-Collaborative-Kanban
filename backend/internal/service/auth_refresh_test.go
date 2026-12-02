package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"kanban/internal/config"
	"kanban/internal/models"
	"kanban/internal/repository"
	"kanban/internal/utils"
)

// ---- refresh token fake ---------------------------------------------------

type fakeRefresh struct {
	byHash  map[string]*models.RefreshToken
	nextID  uint
	revoked int
}

func newFakeRefresh() *fakeRefresh {
	return &fakeRefresh{byHash: map[string]*models.RefreshToken{}}
}

func (f *fakeRefresh) Create(_ context.Context, token *models.RefreshToken) error {
	f.nextID++
	token.ID = f.nextID
	f.byHash[token.TokenHash] = token
	return nil
}

func (f *fakeRefresh) FindByHash(_ context.Context, hash string) (*models.RefreshToken, error) {
	if token, ok := f.byHash[hash]; ok {
		return token, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeRefresh) Revoke(_ context.Context, id uint) error {
	for _, token := range f.byHash {
		if token.ID == id && token.RevokedAt == nil {
			now := time.Now().UTC()
			token.RevokedAt = &now
			f.revoked++
		}
	}
	return nil
}

func (f *fakeRefresh) RevokeAllForUser(_ context.Context, userID uint, now time.Time) error {
	for _, token := range f.byHash {
		if token.UserID == userID && token.RevokedAt == nil {
			revoked := now
			token.RevokedAt = &revoked
			f.revoked++
		}
	}
	return nil
}

func (f *fakeRefresh) DeleteExpired(_ context.Context, now time.Time) error {
	for hash, token := range f.byHash {
		if token.ExpiresAt.Before(now) {
			delete(f.byHash, hash)
		}
	}
	return nil
}

// ---- helpers --------------------------------------------------------------

func newAuthFixture(t *testing.T) (*AuthService, *fakeRefresh) {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	users := newFakeUsers(&models.User{
		ID:           1,
		Name:         "Alice",
		Email:        "alice@example.test",
		PasswordHash: string(hash),
	})
	refresh := newFakeRefresh()

	svc := NewAuthService(users, refresh, config.JWTConfig{
		Secret:     "test-secret",
		TTL:        30 * time.Minute,
		RefreshTTL: 30 * 24 * time.Hour,
	})
	return svc, refresh
}

func login(t *testing.T, svc *AuthService) *Session {
	t.Helper()
	session, err := svc.Login(context.Background(), "alice@example.test", "password123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return session
}

// ---- tests ----------------------------------------------------------------

func TestLoginIssuesAccessAndRefreshTokens(t *testing.T) {
	svc, refresh := newAuthFixture(t)
	session := login(t, svc)

	if session.AccessToken == "" || session.RefreshToken == "" {
		t.Fatal("expected both tokens")
	}
	if session.ExpiresIn != int64((30 * time.Minute).Seconds()) {
		t.Fatalf("expires_in = %d, want 1800", session.ExpiresIn)
	}

	// The raw refresh token must never be stored verbatim.
	if _, ok := refresh.byHash[hashToken(session.RefreshToken)]; !ok {
		t.Fatal("refresh token is not stored by hash")
	}
	if _, ok := refresh.byHash[session.RefreshToken]; ok {
		t.Fatal("refresh token stored in plaintext")
	}
	if len(refresh.byHash) != 1 {
		t.Fatalf("stored %d tokens, want 1", len(refresh.byHash))
	}
}

func TestAccessTokenCarriesConfiguredTTL(t *testing.T) {
	svc, _ := newAuthFixture(t)
	session := login(t, svc)

	claims, err := utils.ParseToken(session.AccessToken, "test-secret")
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}

	ttl := claims.ExpiresAt.Sub(claims.IssuedAt.Time)
	if ttl != 30*time.Minute {
		t.Fatalf("access token TTL = %v, want 30m", ttl)
	}
	if claims.UserID != 1 {
		t.Fatalf("user id = %d, want 1", claims.UserID)
	}
}

func TestRefreshRotatesAndInvalidatesOldToken(t *testing.T) {
	svc, _ := newAuthFixture(t)
	first := login(t, svc)

	second, err := svc.Refresh(context.Background(), first.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}
	if second.AccessToken == "" {
		t.Fatal("no access token issued on refresh")
	}

	if _, err := svc.Refresh(context.Background(), first.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("reused token error = %v, want ErrInvalidRefreshToken", err)
	}
}

func TestReplayingRevokedTokenKillsTheWholeChain(t *testing.T) {
	svc, refresh := newAuthFixture(t)
	first := login(t, svc)

	second, err := svc.Refresh(context.Background(), first.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	// Replay the already-rotated token: this is the theft signal.
	if _, err := svc.Refresh(context.Background(), first.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("replay error = %v, want ErrInvalidRefreshToken", err)
	}

	// The legitimate holder's token must be dead too, otherwise the attacker
	// keeps the session that the legitimate client just lost.
	if _, err := svc.Refresh(context.Background(), second.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("live token survived replay detection: %v", err)
	}
	if refresh.revoked < 2 {
		t.Fatalf("revoked %d tokens, want at least 2", refresh.revoked)
	}
}

func TestRefreshRejectsExpiredToken(t *testing.T) {
	svc, refresh := newAuthFixture(t)
	session := login(t, svc)

	for _, token := range refresh.byHash {
		token.ExpiresAt = time.Now().Add(-time.Minute)
	}

	if _, err := svc.Refresh(context.Background(), session.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expired token error = %v, want ErrInvalidRefreshToken", err)
	}
}

func TestRefreshRejectsUnknownAndEmptyTokens(t *testing.T) {
	svc, _ := newAuthFixture(t)

	if _, err := svc.Refresh(context.Background(), "not-a-token"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("unknown token error = %v", err)
	}
	if _, err := svc.Refresh(context.Background(), "   "); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("empty token error = %v", err)
	}
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	svc, _ := newAuthFixture(t)
	session := login(t, svc)

	if err := svc.Logout(context.Background(), session.RefreshToken); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := svc.Refresh(context.Background(), session.RefreshToken); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("token still usable after logout: %v", err)
	}

	// Logout is idempotent: unknown tokens are not an error.
	if err := svc.Logout(context.Background(), "unknown"); err != nil {
		t.Fatalf("second logout: %v", err)
	}
}

func TestRegisterIssuesSessionForNewUser(t *testing.T) {
	svc, _ := newAuthFixture(t)

	session, err := svc.Register(context.Background(), "Bob", "Bob@Example.test", "password123", "")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if session.RefreshToken == "" || session.AccessToken == "" {
		t.Fatal("register must issue both tokens")
	}
	if session.User.Email != "bob@example.test" {
		t.Fatalf("email not normalised: %q", session.User.Email)
	}
}
