package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"studyai/internal/domain"
)

// maxResponseBytes ограничивает размер читаемого ответа: защита от
// неожиданно большого тела ответа (NFR-01).
const maxResponseBytes = 1 << 20 // 1 МиБ

// OpenAIProvider обращается к API, совместимому с OpenAI
// (POST {LLM_API_URL} с телом chat/completions).
type OpenAIProvider struct {
	// client не имеет собственного Timeout: срок ожидания задаётся контекстом
	// сервиса генерации, общим для всех трёх попыток (NFR-02).
	client *http.Client
	apiURL string
	apiKey string
	model  string
}

// NewOpenAI создаёт HTTP-реализацию Provider.
func NewOpenAI(opts Options) *OpenAIProvider {
	return &OpenAIProvider{
		client: &http.Client{},
		apiURL: opts.APIURL,
		apiKey: opts.APIKey,
		model:  opts.Model,
	}
}

// chatMessage – одно сообщение в формате chat/completions.
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatRequest – тело запроса к поставщику модели.
type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

// chatResponse – используемая часть ответа поставщика модели.
type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Complete отправляет запрос модели и возвращает текст ответа.
//
// Коды поставщика переводятся во внутренние ошибки домена, чтобы верхние слои
// не зависели от HTTP (таблица 42):
//   - 429 – ErrLLMRateLimited (503);
//   - 401/403 и прочие 4xx – ErrLLMUnavailable (503);
//   - 5xx – ErrLLMUnavailable (503);
//   - превышение срока из контекста – ErrLLMTimeout (504).
func (p *OpenAIProvider) Complete(ctx context.Context, prompt Prompt) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model: p.model,
		Messages: []chatMessage{
			{Role: "system", Content: prompt.System},
			{Role: "user", Content: prompt.User},
		},
		Temperature: 0.2,
	})
	if err != nil {
		return "", fmt.Errorf("llm: подготовка запроса: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.apiURL, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("llm: создание запроса: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return "", mapTransportError(ctx, err)
	}
	defer func() {
		// Тело ответа нужно прочитать до конца, иначе соединение не вернётся
		// в пул; ошибка закрытия на результат не влияет.
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", mapTransportError(ctx, err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", mapStatusError(resp.StatusCode, data)
	}

	var parsed chatResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", fmt.Errorf("%w: ответ поставщика не является ожидаемым JSON: %v", domain.ErrLLMUnavailable, err)
	}
	if len(parsed.Choices) == 0 {
		message := "ответ поставщика не содержит вариантов"
		if parsed.Error != nil && parsed.Error.Message != "" {
			message = "поставщик вернул ошибку: " + parsed.Error.Message
		}
		return "", fmt.Errorf("%w: %s", domain.ErrLLMUnavailable, message)
	}

	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", fmt.Errorf("%w: модель вернула пустой ответ", domain.ErrLLMUnavailable)
	}
	return content, nil
}

// mapTransportError переводит ошибку соединения в доменную: истёкший срок
// ожидания – это ErrLLMTimeout, всё остальное – ErrLLMUnavailable.
func mapTransportError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded),
		errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("%w: %v", domain.ErrLLMTimeout, err)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%w: обращение к модели отменено: %v", domain.ErrLLMTimeout, err)
	}
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %v", domain.ErrLLMTimeout, err)
	}
	return fmt.Errorf("%w: %v", domain.ErrLLMUnavailable, err)
}

// mapStatusError переводит код ответа поставщика в доменную ошибку.
func mapStatusError(status int, body []byte) error {
	switch {
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("%w: поставщик ограничил частоту обращений (код 429)", domain.ErrLLMRateLimited)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("%w: поставщик отклонил ключ API (код %d)", domain.ErrLLMUnavailable, status)
	case status >= http.StatusInternalServerError:
		return fmt.Errorf("%w: поставщик вернул код %d", domain.ErrLLMUnavailable, status)
	default:
		return fmt.Errorf("%w: поставщик вернул код %d: %s", domain.ErrLLMUnavailable, status, bodySnippet(body))
	}
}

// bodySnippet возвращает короткий фрагмент тела ответа для журнала и
// сообщения об ошибке: полный ответ может содержать лишние данные.
func bodySnippet(body []byte) string {
	const limit = 300
	text := strings.TrimSpace(string(body))
	if len(text) > limit {
		return text[:limit] + "…"
	}
	return text
}
