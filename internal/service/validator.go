package service

import (
	"errors"
	"fmt"
	"strings"

	"studyai/internal/domain"
)

// ValidateContent проверяет ответ модели и возвращает канонический JSON.
//
// Правила проверки совпадают с правилами сохранения материала (таблица 37),
// поэтому ответ модели и данные клиента проверяются одной функцией
// (FR-08). Любая ошибка оборачивается в domain.ErrInvalidStructure: сервис
// генерации по ней решает повторить запрос.
func ValidateContent(params domain.GenerationParams, raw string) (domain.Content, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return domain.Content{}, fmt.Errorf("%w: модель вернула пустой ответ", domain.ErrInvalidStructure)
	}
	// Литерал null – частный случай пустого ответа: обращение к полям такой
	// структуры приводило бы к панике (ошибка из таблицы 45).
	if trimmed == "null" {
		return domain.Content{}, fmt.Errorf("%w: модель вернула null вместо JSON-объекта", domain.ErrInvalidStructure)
	}

	body, err := extractJSON(trimmed)
	if err != nil {
		return domain.Content{}, fmt.Errorf("%w: %v", domain.ErrInvalidStructure, err)
	}

	canonical, err := domain.DecodeContent(params.Type, []byte(body))
	if err != nil {
		return domain.Content{}, fmt.Errorf("%w: %v", domain.ErrInvalidStructure, err)
	}

	// Число вопросов должно совпасть с заказанным: ответ модели на семь
	// вопросов вместо пяти – тоже неверная структура (FR-08).
	if params.Type == domain.TypeTest && params.QuestionCount > 0 {
		if got := domain.QuestionCount(params.Type, canonical); got != params.QuestionCount {
			return domain.Content{}, fmt.Errorf(
				"%w: ожидалось вопросов %d, модель вернула %d",
				domain.ErrInvalidStructure, params.QuestionCount, got,
			)
		}
	}

	return domain.Content{Type: params.Type, JSON: canonical}, nil
}

// extractJSON выделяет JSON-объект из ответа модели.
//
// Модели часто добавляют обёртку «```json … ```» или пояснение до и после
// объекта. Валидатор удаляет обёртку и берёт текст от первой «{» до последней
// «}» – это исправление ошибки из таблицы 45.
func extractJSON(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	text = stripCodeFence(text)

	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	switch {
	case start < 0 || end < 0:
		return "", errors.New("в ответе нет JSON-объекта: ожидается текст, начинающийся с «{»")
	case end <= start:
		return "", errors.New("JSON-объект в ответе не закрыт")
	}
	return text[start : end+1], nil
}

// stripCodeFence удаляет обёртку из обратных кавычек: ```json … ``` или ``` … ```.
func stripCodeFence(text string) string {
	if !strings.HasPrefix(text, "```") {
		return text
	}
	trimmed := strings.TrimPrefix(text, "```")
	// После ``` может стоять имя языка: json, JSON, javascript.
	if i := strings.IndexAny(trimmed, "\r\n"); i >= 0 {
		language := strings.ToLower(strings.TrimSpace(trimmed[:i]))
		switch language {
		case "", "json", "javascript", "js":
			trimmed = trimmed[i+1:]
		}
	}
	if i := strings.LastIndex(trimmed, "```"); i >= 0 {
		trimmed = trimmed[:i]
	}
	return strings.TrimSpace(trimmed)
}
