package domain

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxEmailLength – максимальная длина адреса электронной почты (таблица 37).
const MaxEmailLength = 254

// emailPattern – упрощённая проверка формата name@domain.tld. Полная проверка
// по RFC 5322 избыточна: адрес всё равно подтверждается письмом, а формат нужен
// только для защиты от явных опечаток.
var emailPattern = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// User – учётная запись (FR-01, FR-02). PasswordHash никогда не попадает в
// JSON: тег json:"-" исключает утечку хэша в ответах REST API (NFR-04).
type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

// NormalizeEmail приводит адрес к виду, в котором он хранится в БД:
// пробелы по краям удаляются, регистр приводится к нижнему. Благодаря этому
// Teacher@Example.com и teacher@example.com – один и тот же пользователь.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateEmail проверяет длину и формат адреса.
func ValidateEmail(email string) error {
	n := utf8.RuneCountInString(email)
	switch {
	case n == 0:
		return Invalid("email", "адрес электронной почты обязателен")
	case n > MaxEmailLength:
		return Invalid("email", "адрес электронной почты длиннее 254 символов")
	case !emailPattern.MatchString(email):
		return Invalid("email", "неверный формат адреса электронной почты")
	}
	return nil
}
