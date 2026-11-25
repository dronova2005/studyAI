package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

// NewUser нормализует email и валидирует базовые поля.
func NewUser(email string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if n := utf8.RuneCountInString(email); n == 0 || n > 254 {
		return User{}, fmt.Errorf("%w: email length must be 1..254", ErrValidation)
	}
	if !strings.Contains(email, "@") || strings.HasPrefix(email, "@") || strings.HasSuffix(email, "@") {
		return User{}, fmt.Errorf("%w: invalid email format", ErrValidation)
	}
	return User{Email: email}, nil
}

func ValidatePassword(pw string) error {
	n := utf8.RuneCountInString(pw)
	if n < 8 || n > 72 { // ограничение bcrypt — 72 байта
		return fmt.Errorf("%w: password length must be 8..72", ErrValidation)
	}
	return nil
}

var _ = errors.New // keep import used if unused
