package service

import (
	"context"
	"errors"

	"studyai/internal/auth"
	"studyai/internal/domain"
)

// UserStore – часть репозитория пользователей, нужная сервису аутентификации.
type UserStore interface {
	// Create добавляет пользователя и возвращает запись с id и датой создания.
	Create(ctx context.Context, email, passwordHash string) (domain.User, error)
	// GetByEmail находит пользователя по адресу.
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	// GetByID находит пользователя по идентификатору.
	GetByID(ctx context.Context, id int64) (domain.User, error)
}

// AuthService – регистрация и вход (FR-01, FR-02).
type AuthService struct {
	users  UserStore
	tokens *auth.TokenManager
}

// NewAuthService создаёт сервис аутентификации.
func NewAuthService(users UserStore, tokens *auth.TokenManager) *AuthService {
	return &AuthService{users: users, tokens: tokens}
}

// Register проверяет адрес и пароль, хэширует пароль, создаёт учётную запись
// и сразу выпускает токен, чтобы пользователю не нужно было входить повторно.
func (s *AuthService) Register(ctx context.Context, email, password string) (domain.User, string, error) {
	normalized := domain.NormalizeEmail(email)
	if err := domain.ValidateEmail(normalized); err != nil {
		return domain.User{}, "", err
	}
	if err := auth.ValidatePassword(password); err != nil {
		return domain.User{}, "", err
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return domain.User{}, "", err
	}

	user, err := s.users.Create(ctx, normalized, hash)
	if err != nil {
		// Дубликат проверяется на уровне БД ограничением UNIQUE(email):
		// предварительная проверка запросом не нужна и не защищает от гонки.
		if errors.Is(err, domain.ErrDuplicate) {
			return domain.User{}, "", domain.Wrap(domain.ErrDuplicate, "адрес уже зарегистрирован")
		}
		return domain.User{}, "", err
	}

	token, err := s.tokens.Issue(user.ID, user.Email)
	if err != nil {
		return domain.User{}, "", err
	}
	return user, token, nil
}

// Login проверяет учётные данные и выпускает токен.
//
// Для неверного адреса и неверного пароля возвращается одна и та же ошибка:
// иначе можно было бы выяснить, какие адреса зарегистрированы (таблица 41).
func (s *AuthService) Login(ctx context.Context, email, password string) (domain.User, string, error) {
	normalized := domain.NormalizeEmail(email)
	if normalized == "" || password == "" {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}

	user, err := s.users.GetByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.User{}, "", domain.ErrInvalidCredentials
		}
		return domain.User{}, "", err
	}

	if !auth.CheckPassword(user.PasswordHash, password) {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}

	token, err := s.tokens.Issue(user.ID, user.Email)
	if err != nil {
		return domain.User{}, "", err
	}
	return user, token, nil
}

// CurrentUser возвращает пользователя по идентификатору из токена.
// Используется конечной точкой GET /api/auth/me (FR-02).
func (s *AuthService) CurrentUser(ctx context.Context, userID int64) (domain.User, error) {
	if userID <= 0 {
		return domain.User{}, domain.ErrUnauthorized
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		// Учётная запись удалена после выпуска токена – сеанс недействителен.
		if errors.Is(err, domain.ErrNotFound) {
			return domain.User{}, domain.ErrUnauthorized
		}
		return domain.User{}, err
	}
	return user, nil
}
