// Package auth выполняет криптографические операции входа: хэширование
// паролей bcrypt и выпуск/проверку токенов JWT (FR-01, FR-02).
package auth

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"studyai/internal/domain"
)

// Ограничения пароля (таблица 41): минимум 8 символов, максимум 72 байта –
// это ограничение самого bcrypt, более длинный пароль он молча обрезает.
const (
	MinPasswordLength = 8
	MaxPasswordBytes  = 72
)

// HashPassword проверяет пароль и возвращает хэш bcrypt с солью.
// Соль генерируется внутри bcrypt, поэтому два одинаковых пароля дают
// разные хэши.
func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", domain.Invalid("password", "не удалось вычислить хэш пароля")
	}
	return string(hash), nil
}

// CheckPassword сравнивает пароль с сохранённым хэшем. Сравнение выполняется
// за постоянное время средствами bcrypt, поэтому уязвимость к тайминговым
// атакам отсутствует.
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// ValidatePassword проверяет длину пароля до хэширования.
func ValidatePassword(password string) error {
	switch {
	case utf8.RuneCountInString(strings.TrimSpace(password)) == 0:
		return domain.Invalid("password", "пароль обязателен")
	case utf8.RuneCountInString(password) < MinPasswordLength:
		return domain.Invalid("password", "пароль должен содержать не менее 8 символов")
	case len(password) > MaxPasswordBytes:
		return domain.Invalid("password", "пароль должен быть не длиннее 72 байт")
	}
	return nil
}
