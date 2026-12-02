package utils

import (
	"testing"
	"time"
)

func TestGenerateTokenIsUniquePerCall(t *testing.T) {
	first, err := GenerateToken(7, "secret", time.Minute)
	if err != nil {
		t.Fatalf("generate first: %v", err)
	}
	second, err := GenerateToken(7, "secret", time.Minute)
	if err != nil {
		t.Fatalf("generate second: %v", err)
	}
	if first == second {
		t.Fatal("two tokens minted in the same second are identical; jti is missing")
	}

	claims, err := ParseToken(second, "secret")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.ID == "" {
		t.Fatal("token has no jti")
	}
	if claims.UserID != 7 {
		t.Fatalf("user id = %d, want 7", claims.UserID)
	}
}

func TestParseTokenRejectsWrongSecret(t *testing.T) {
	raw, err := GenerateToken(1, "secret", time.Minute)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := ParseToken(raw, "other-secret"); err == nil {
		t.Fatal("token signed with another secret was accepted")
	}
}
