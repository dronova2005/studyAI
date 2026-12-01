package auth

import (
	"testing"
	"time"
)

// TestTokenIssueAndParse проверяет выпуск и разбор токена.
func TestTokenIssueAndParse(t *testing.T) {
	manager := NewTokenManager("test-secret-0123456789", time.Hour)

	token, err := manager.Issue(42, "teacher@example.com")
	if err != nil {
		t.Fatalf("выпуск токена: %v", err)
	}

	claims, err := manager.Parse(token)
	if err != nil {
		t.Fatalf("разбор токена: %v", err)
	}
	if claims.UserID != 42 {
		t.Fatalf("идентификатор: %d", claims.UserID)
	}
	if claims.Email != "teacher@example.com" {
		t.Fatalf("адрес: %q", claims.Email)
	}
}

// TestTokenExpired проверяет, что истёкший токен отклоняется: срок действия
// задаётся при выпуске.
func TestTokenExpired(t *testing.T) {
	manager := NewTokenManager("test-secret-0123456789", -time.Minute)
	token, err := manager.Issue(1, "student@example.com")
	if err != nil {
		t.Fatalf("выпуск токена: %v", err)
	}
	if _, err := manager.Parse(token); err == nil {
		t.Fatal("истёкший токен принят")
	}
}

// TestTokenWrongSecret проверяет, что токен с другой подписью отклоняется.
func TestTokenWrongSecret(t *testing.T) {
	issuer := NewTokenManager("test-secret-0123456789", time.Hour)
	token, err := issuer.Issue(1, "student@example.com")
	if err != nil {
		t.Fatalf("выпуск токена: %v", err)
	}

	other := NewTokenManager("another-secret-0123456789", time.Hour)
	if _, err := other.Parse(token); err == nil {
		t.Fatal("токен с чужой подписью принят")
	}
}

// TestTokenTampered проверяет, что изменённый токен отклоняется.
func TestTokenTampered(t *testing.T) {
	manager := NewTokenManager("test-secret-0123456789", time.Hour)
	token, err := manager.Issue(1, "student@example.com")
	if err != nil {
		t.Fatalf("выпуск токена: %v", err)
	}

	tampered := token[:len(token)-2] + "aa"
	if _, err := manager.Parse(tampered); err == nil {
		t.Fatal("изменённый токен принят")
	}
}

// TestTokenTTL проверяет, что срок действия токена доступен обработчику:
// он используется как Max-Age cookie.
func TestTokenTTL(t *testing.T) {
	manager := NewTokenManager("test-secret-0123456789", 24*time.Hour)
	if manager.TTL() != 24*time.Hour {
		t.Fatalf("TTL: %s", manager.TTL())
	}
}
