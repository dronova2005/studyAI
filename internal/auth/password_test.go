package auth

import (
	"errors"
	"testing"

	"studyai/internal/domain"
)

// TestHashAndCheckPassword проверяет хэширование и проверку пароля.
func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("хэширование: %v", err)
	}
	if hash == "password123" {
		t.Fatal("пароль сохранён в открытом виде")
	}
	if !CheckPassword(hash, "password123") {
		t.Fatal("верный пароль не принят")
	}
	if CheckPassword(hash, "password124") {
		t.Fatal("неверный пароль принят")
	}
}

// TestHashPasswordUsesSalt проверяет, что два одинаковых пароля дают разные
// хэши: соль генерируется внутри bcrypt.
func TestHashPasswordUsesSalt(t *testing.T) {
	first, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("хэширование: %v", err)
	}
	second, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("хэширование: %v", err)
	}
	if first == second {
		t.Fatal("хэши совпали: соль не используется")
	}
}

// TestValidatePassword проверяет границы длины пароля (таблица 41).
func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{name: "пустой", password: "", wantErr: true},
		{name: "из пробелов", password: "        ", wantErr: true},
		{name: "7 символов", password: "1234567", wantErr: true},
		{name: "8 символов", password: "12345678", wantErr: false},
		{name: "72 байта латиницы", password: repeat("a", 72), wantErr: false},
		{name: "73 байта латиницы", password: repeat("a", 73), wantErr: true},
		{name: "русские буквы", password: "пароль123", wantErr: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidatePassword(test.password)
			if test.wantErr && err == nil {
				t.Fatal("ожидалась ошибка")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			if test.wantErr && !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("ошибка должна быть доменной: %v", err)
			}
		})
	}
}

// repeat повторяет строку n раз.
func repeat(value string, n int) string {
	result := make([]byte, 0, len(value)*n)
	for i := 0; i < n; i++ {
		result = append(result, value...)
	}
	return string(result)
}
