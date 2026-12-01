package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TokenIssuer – значение поля iss в токене. Проверяется при разборе, поэтому
// токен, выпущенный другим приложением с тем же секретом, не принимается.
const TokenIssuer = "studyai"

// Claims – полезная нагрузка токена. Пароль и хэш в токен не попадают:
// в нём только идентификатор и адрес пользователя.
type Claims struct {
	UserID int64  `json:"uid"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}

// TokenManager выпускает и проверяет токены JWT с подписью HMAC-SHA256.
type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

// NewTokenManager создаёт менеджер токенов. ttl – срок действия;
// для проекта он равен 24 часам (таблица 36).
func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl}
}

// TTL возвращает срок действия токена: он используется как Max-Age cookie.
func (m *TokenManager) TTL() time.Duration { return m.ttl }

// Issue выпускает подписанный токен для пользователя.
func (m *TokenManager) Issue(userID int64, email string) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID: userID,
		Email:  email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    TokenIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.ttl)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("auth: подпись токена: %w", err)
	}
	return signed, nil
}

// Parse проверяет подпись, срок действия и издателя токена.
func (m *TokenManager) Parse(raw string) (Claims, error) {
	var claims Claims
	token, err := jwt.ParseWithClaims(raw, &claims, func(token *jwt.Token) (any, error) {
		// Алгоритм фиксирован: подмена alg на none или RS256 невозможна.
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("auth: неожиданный алгоритм подписи %v", token.Header["alg"])
		}
		return m.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(TokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Claims{}, fmt.Errorf("auth: проверка токена: %w", err)
	}
	if !token.Valid {
		return Claims{}, errors.New("auth: токен недействителен")
	}
	if claims.UserID <= 0 {
		return Claims{}, errors.New("auth: в токене отсутствует идентификатор пользователя")
	}
	return claims, nil
}
