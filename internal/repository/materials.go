package repository

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"studyai/internal/domain"
)

// listLimit ограничивает число возвращаемых карточек: список интерфейса
// показывает не более 500 последних материалов (FR-11).
const listLimit = 500

// MaterialRepository – операции с таблицей materials.
type MaterialRepository struct {
	pool *pgxpool.Pool
}

// NewMaterialRepository создаёт репозиторий материалов.
func NewMaterialRepository(pool *pgxpool.Pool) *MaterialRepository {
	return &MaterialRepository{pool: pool}
}

// createMaterialSQL сохраняет материал. Ограничение UNIQUE (user_id,
// content_hash) защищает от дублей даже при одновременных запросах.
const createMaterialSQL = `
INSERT INTO materials (user_id, topic, material_type, level, content, content_hash)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, created_at`

// Create сохраняет материал и возвращает его с присвоенными id и датой.
func (r *MaterialRepository) Create(ctx context.Context, material domain.Material) (domain.Material, error) {
	err := r.pool.QueryRow(ctx, createMaterialSQL,
		material.UserID,
		material.Topic,
		string(material.Type),
		string(material.Level),
		[]byte(material.Content),
		material.ContentHash,
	).Scan(&material.ID, &material.CreatedAt)
	if err != nil {
		return domain.Material{}, mapErr(err)
	}
	return material, nil
}

// listMaterialsSQL возвращает карточки материалов пользователя.
//
// Одно условие user_id = $1 скрывает чужие записи во всех операциях списка
// (NFR-05). Пустой параметр отключает соответствующее условие фильтра, а
// символы % и _ в строке поиска экранируются, чтобы искались как обычные
// знаки. Поиск без учёта регистра работает для кириллицы благодаря локали
// ru_RU.UTF-8 (FR-17).
//
// Предел строк добавляется из listLimit: значение должно совпадать с тем,
// которое применяет хранилище в памяти, иначе поведение режимов разойдётся.
const listMaterialsSQLBase = `
SELECT id, topic, material_type, level, created_at
FROM materials
WHERE user_id = $1
  AND ($2::text = '' OR material_type = $2::text)
  AND ($3::text = '' OR level = $3::text)
  AND ($4::text = '' OR topic ILIKE '%' || $4::text || '%' ESCAPE '\')
ORDER BY created_at DESC, id DESC
LIMIT `

// listMaterialsSQL – готовый запрос списка с подставленным пределом строк.
var listMaterialsSQL = listMaterialsSQLBase + strconv.Itoa(listLimit)

// List возвращает карточки материалов пользователя по фильтру.
func (r *MaterialRepository) List(ctx context.Context, userID int64, filter domain.MaterialFilter) ([]domain.MaterialSummary, error) {
	rows, err := r.pool.Query(ctx, listMaterialsSQL,
		userID,
		string(filter.Type),
		string(filter.Level),
		escapeLike(filter.Query),
	)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()

	items := make([]domain.MaterialSummary, 0, 16)
	for rows.Next() {
		var (
			id        int64
			topic     string
			kind      string
			level     string
			createdAt time.Time
		)
		if err := rows.Scan(&id, &topic, &kind, &level, &createdAt); err != nil {
			return nil, mapErr(err)
		}
		items = append(items, domain.MaterialSummary{
			ID:        id,
			Topic:     topic,
			Type:      domain.MaterialType(kind),
			Level:     domain.Level(level),
			CreatedAt: createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr(err)
	}
	return items, nil
}

// getMaterialSQL возвращает материал только его владельцу: условие по user_id
// исключает доступ к чужой записи и не позволяет узнать о её существовании
// (NFR-05).
const getMaterialSQL = `
SELECT id, user_id, topic, material_type, level, content, content_hash, created_at
FROM materials
WHERE id = $1 AND user_id = $2`

// Get возвращает материал пользователя.
func (r *MaterialRepository) Get(ctx context.Context, userID, id int64) (domain.Material, error) {
	var (
		material  domain.Material
		kind      string
		level     string
		content   []byte
		createdAt time.Time
	)
	err := r.pool.QueryRow(ctx, getMaterialSQL, id, userID).Scan(
		&material.ID, &material.UserID, &material.Topic, &kind, &level,
		&content, &material.ContentHash, &createdAt,
	)
	if err != nil {
		return domain.Material{}, mapErr(err)
	}
	material.Type = domain.MaterialType(kind)
	material.Level = domain.Level(level)
	material.Content = json.RawMessage(content)
	material.CreatedAt = createdAt
	return material, nil
}

// deleteMaterialSQL удаляет материал только его владельцу.
const deleteMaterialSQL = `DELETE FROM materials WHERE id = $1 AND user_id = $2`

// Delete удаляет материал. Если строка не найдена (в том числе потому, что
// материал принадлежит другому пользователю), возвращается domain.ErrNotFound.
func (r *MaterialRepository) Delete(ctx context.Context, userID, id int64) error {
	tag, err := r.pool.Exec(ctx, deleteMaterialSQL, id, userID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// likeEscaper экранирует символы, которые имеют специальный смысл в ILIKE.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// escapeLike превращает строку поиска в шаблон, в котором % и _ ищутся как
// обычные символы.
func escapeLike(query string) string {
	return likeEscaper.Replace(query)
}
