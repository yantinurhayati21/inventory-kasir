package auth

import (
	"testing"
	"time"
)

func TestIssueAndParse(t *testing.T) {
	tm := NewTokenManager("test-secret", time.Hour)
	tok, exp, err := tm.Issue(Claims{UserID: 42, Name: "Rina", Role: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(exp) <= 0 {
		t.Fatal("expiry should be in the future")
	}
	c, err := tm.Parse(tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.UserID != 42 || c.Name != "Rina" || !c.IsOwner() {
		t.Fatalf("unexpected claims: %+v", c)
	}
}

func TestParseRejectsExpiredToken(t *testing.T) {
	tm := NewTokenManager("test-secret", time.Minute)
	tok, _, _ := tm.Issue(Claims{UserID: 1})
	tm.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if _, err := tm.Parse(tok); err == nil {
		t.Fatal("expired token should be rejected")
	}
}

func TestParseRejectsWrongSecretAndGarbage(t *testing.T) {
	tok, _, _ := NewTokenManager("secret-a", time.Hour).Issue(Claims{UserID: 1})
	other := NewTokenManager("secret-b", time.Hour)
	if _, err := other.Parse(tok); err == nil {
		t.Fatal("token signed with another secret should be rejected")
	}
	if _, err := other.Parse("not-a-token"); err == nil {
		t.Fatal("garbage should be rejected")
	}
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "correct horse") {
		t.Fatal("right password should match")
	}
	if CheckPassword(h, "wrong horse") {
		t.Fatal("wrong password should not match")
	}
}
