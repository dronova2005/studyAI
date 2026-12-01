package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Section – раздел конспекта.
type Section struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
}

// Notes – содержимое конспекта (FR-09): заголовок и не менее трёх разделов.
type Notes struct {
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
}

// MinNotesSections – минимальное число разделов конспекта (таблица 37).
const MinNotesSections = 3

// Question – вопрос теста: текст, ровно четыре варианта и номер верного.
type Question struct {
	Text    string    `json:"text"`
	Options [4]string `json:"options"`
	Correct int       `json:"correct"`
}

// Test – содержимое теста (FR-09): заголовок и список вопросов.
type Test struct {
	Title     string     `json:"title"`
	Questions []Question `json:"questions"`
}

// MaxQuestionsPerTest – верхняя граница числа вопросов в одном тесте.
// Совпадает с MaxQuestionCount и защищает от ответа модели на 10 000 вопросов.
const MaxQuestionsPerTest = MaxQuestionCount

// Content – проверенное содержимое материала: тип и канонический JSON.
// Используется сервисом генерации, чтобы вернуть результат в одном значении.
type Content struct {
	Type MaterialType
	JSON json.RawMessage
}

// Validate проверяет структуру конспекта.
func (n Notes) Validate() error {
	if strings.TrimSpace(n.Title) == "" {
		return Invalid("content", "заголовок конспекта не должен быть пустым")
	}
	if len(n.Sections) < MinNotesSections {
		return Invalid("content", fmt.Sprintf("конспект должен содержать не менее %d разделов", MinNotesSections))
	}
	for i, s := range n.Sections {
		if strings.TrimSpace(s.Heading) == "" {
			return Invalid("content", fmt.Sprintf("раздел %d: заголовок не должен быть пустым", i+1))
		}
		if strings.TrimSpace(s.Text) == "" {
			return Invalid("content", fmt.Sprintf("раздел %d: текст не должен быть пустым", i+1))
		}
	}
	return nil
}

// Validate проверяет структуру теста.
func (t Test) Validate() error {
	if strings.TrimSpace(t.Title) == "" {
		return Invalid("content", "заголовок теста не должен быть пустым")
	}
	if len(t.Questions) == 0 {
		return Invalid("content", "тест не содержит вопросов")
	}
	if len(t.Questions) > MaxQuestionsPerTest {
		return Invalid("content", fmt.Sprintf("тест не может содержать больше %d вопросов", MaxQuestionsPerTest))
	}
	for i, q := range t.Questions {
		if strings.TrimSpace(q.Text) == "" {
			return Invalid("content", fmt.Sprintf("вопрос %d: текст не должен быть пустым", i+1))
		}
		for j, opt := range q.Options {
			if strings.TrimSpace(opt) == "" {
				return Invalid("content", fmt.Sprintf("вопрос %d: вариант %d не должен быть пустым", i+1, j+1))
			}
		}
		if q.Correct < 0 || q.Correct >= len(q.Options) {
			return Invalid("content", fmt.Sprintf("вопрос %d: номер верного варианта должен быть от 0 до 3", i+1))
		}
	}
	return nil
}

// DecodeContent разбирает JSON содержимого материала в соответствии с типом,
// проверяет структуру и возвращает каноническое представление: поля в порядке
// объявления структуры, без лишних пробелов.
//
// Канонизация нужна для content_hash: клиент может отправить тот же материал
// с другими пробелами, и без нормализации получился бы другой хэш, то есть
// дубль (ошибка из таблицы 45).
//
// Неизвестные поля считаются ошибкой (например, "questions" у конспекта):
// это защищает от незаметной потери данных.
func DecodeContent(materialType MaterialType, raw []byte) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	switch {
	case len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")):
		return nil, Invalid("content", "содержимое материала не передано")
	}

	switch materialType {
	case TypeNotes:
		var notes Notes
		if err := decodeStrict(trimmed, &notes); err != nil {
			return nil, Invalid("content", "содержимое конспекта не соответствует структуре: "+err.Error())
		}
		if err := notes.Validate(); err != nil {
			return nil, err
		}
		return marshalContent(notes)
	case TypeTest:
		// Тест разбирается в промежуточную структуру с вариантами в срезе:
		// только так можно проверить, что вариантов РОВНО четыре. Массив
		// [4]string молча отбросил бы лишние варианты или оставил пустые
		// места при недостающих (таблица 37).
		var wire testWire
		if err := decodeStrict(trimmed, &wire); err != nil {
			return nil, Invalid("content", "содержимое теста не соответствует структуре: "+err.Error())
		}
		test, err := wire.toTest()
		if err != nil {
			return nil, err
		}
		if err := test.Validate(); err != nil {
			return nil, err
		}
		return marshalContent(test)
	default:
		return nil, Invalid("type", "недопустимый тип материала: ожидается notes или test")
	}
}

// testWire – промежуточная структура для разбора теста: варианты ответа
// читаются срезом, чтобы проверить их точное количество.
type testWire struct {
	Title     string         `json:"title"`
	Questions []questionWire `json:"questions"`
}

// questionWire – промежуточная структура одного вопроса.
type questionWire struct {
	Text    string   `json:"text"`
	Options []string `json:"options"`
	Correct int      `json:"correct"`
}

// toTest переносит разобранные данные в модель и проверяет число вариантов.
func (w testWire) toTest() (Test, error) {
	test := Test{Title: w.Title, Questions: make([]Question, 0, len(w.Questions))}
	for i, question := range w.Questions {
		if len(question.Options) != 4 {
			return Test{}, Invalid("content",
				fmt.Sprintf("вопрос %d: должно быть ровно 4 варианта ответа, получено %d", i+1, len(question.Options)))
		}
		var options [4]string
		copy(options[:], question.Options)
		test.Questions = append(test.Questions, Question{
			Text:    question.Text,
			Options: options,
			Correct: question.Correct,
		})
	}
	return test, nil
}

// QuestionCount возвращает число вопросов теста; для конспекта всегда 0.
func QuestionCount(materialType MaterialType, canonical []byte) int {
	if materialType != TypeTest {
		return 0
	}
	var test Test
	if err := json.Unmarshal(canonical, &test); err != nil {
		return 0
	}
	return len(test.Questions)
}

// ContentHash вычисляет SHA-256 от канонического JSON содержимого и возвращает
// 64 шестнадцатеричных символа – ровно столько, сколько хранит столбец
// content_hash CHAR(64) (таблица 38).
func ContentHash(canonical []byte) string {
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// marshalContent сериализует структуру заново, чтобы получить каноническую
// форму без пробелов и в постоянном порядке полей.
func marshalContent(v any) (json.RawMessage, error) {
	out, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("domain: сериализация содержимого: %w", err)
	}
	return json.RawMessage(out), nil
}

// decodeStrict разбирает ровно один JSON-объект, запрещает неизвестные поля и
// данные после закрывающей скобки.
func decodeStrict(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return errors.New("после JSON-объекта есть лишние данные")
	}
	return nil
}
