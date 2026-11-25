package repository

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"studyai/internal/domain"
)

type MaterialFilter struct {
	Type  string
	Level string
	Query string
}

type MaterialRepository struct{ pool *pgxpool.Pool }

func NewMaterialRepository(pool *pgxpool.Pool) *MaterialRepository {
	return &MaterialRepository{pool: pool}
}

func (r *MaterialRepository) Create(ctx context.Context, m domain.Material) (domain.Material, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO materials (user_id, topic, material_type, level, content, content_hash)
		 VALUES ($1,$2,$3,$4,$5,$6)
		 RETURNING id, created_at`,
		m.UserID, m.Topic, string(m.Type), string(m.Level), []byte(m.Content), m.ContentHash)
	if err := row.Scan(&m.ID, &m.CreatedAt); err != nil {
		return domain.Material{}, mapErr(err)
	}
	return m, nil
}

func (r *MaterialRepository) List(ctx context.Context, userID int64, f MaterialFilter) ([]domain.Material, error) {
	q := strings.ReplaceAll(f.Query, `\`, `\\`)
	q = strings.ReplaceAll(q, `%`, `\%`)
	q = strings.ReplaceAll(q, `_`, `\_`)

	rows, err := r.pool.Query(ctx,
		`SELECT id, topic, material_type, level, created_at
		 FROM materials
		 WHERE user_id = $1
		   AND ($2 = '' OR material_type = $2)
		   AND ($3 = '' OR level = $3)
		   AND ($4 = '' OR topic ILIKE '%' || $4 || '%' ESCAPE '\')
		 ORDER BY created_at DESC LIMIT 500`,
		userID, f.Type, f.Level, q)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()

	out := make([]domain.Material, 0)
	for rows.Next() {
		var m domain.Material
		var typ, lvl string
		if err := rows.Scan(&m.ID, &m.Topic, &typ, &lvl, &m.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		m.UserID = userID
		m.Type = domain.MaterialType(typ)
		m.Level = domain.Level(lvl)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *MaterialRepository) Get(ctx context.Context, userID, id int64) (domain.Material, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT id, user_id, topic, material_type, level, content, content_hash, created_at
		 FROM materials WHERE id = $1 AND user_id = $2`, id, userID)
	var m domain.Material
	var typ, lvl string
	var content []byte
	if err := row.Scan(&m.ID, &m.UserID, &m.Topic, &typ, &lvl, &content, &m.ContentHash, &m.CreatedAt); err != nil {
		return domain.Material{}, mapErr(err)
	}
	m.Type = domain.MaterialType(typ)
	m.Level = domain.Level(lvl)
	m.Content = json.RawMessage(content)
	return m, nil
}

func (r *MaterialRepository) Delete(ctx context.Context, userID, id int64) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM materials WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
