package auth

import (
	"testing"
	"time"
)

func TestTokenRoundTrip(t *testing.T) {
	m := NewTokenManager("secret", time.Hour)
	token, err := m.Issue(42, "alice", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	c, err := m.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if c.UserID != 42 || c.Username != "alice" || c.Role != RoleUser {
		t.Fatalf("unexpected claims: %+v", c)
	}
}

func TestVerifyRejectsBadTokens(t *testing.T) {
	token, _ := NewTokenManager("a", time.Hour).Issue(1, "bob", RoleUser)
	if _, err := NewTokenManager("b", time.Hour).Verify(token); err == nil {
		t.Error("accepted a token signed with another secret")
	}

	expired, _ := NewTokenManager("a", -time.Minute).Issue(1, "bob", RoleUser)
	if _, err := NewTokenManager("a", time.Hour).Verify(expired); err == nil {
		t.Error("accepted an expired token")
	}

	if _, err := NewTokenManager("a", time.Hour).Verify("not-a-token"); err == nil {
		t.Error("accepted garbage")
	}
}

func TestPassword(t *testing.T) {
	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "secret123") {
		t.Error("correct password rejected")
	}
	if CheckPassword(hash, "wrong") {
		t.Error("wrong password accepted")
	}
}
