package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-backend/internal/model"
)

type EventRepository struct {
	db *pgxpool.Pool
}

func NewEventRepository(db *pgxpool.Pool) *EventRepository {
	return &EventRepository{db: db}
}

// EventFilter dipakai endpoint GET /events.
type EventFilter struct {
	Search string
	Limit  int
	Offset int
}

const eventWhere = `WHERE ($1 = '' OR strpos(lower(e.name), lower($1)) > 0
	OR strpos(lower(e.description), lower($1)) > 0)`

func (r *EventRepository) Create(ctx context.Context, e *model.Event) error {
	const query = `
		INSERT INTO events (name, description, location, image, image_id, user_id, datetime)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at`

	err := r.db.QueryRow(ctx, query,
		e.Name, e.Description, e.Location, e.Image, e.ImageID, e.UserID, e.DateTime,
	).Scan(&e.ID, &e.CreatedAt, &e.UpdatedAt)
	return err
}

func (r *EventRepository) FindByID(ctx context.Context, id int64) (*model.Event, error) {
	const query = `
		SELECT id, name, description, location, image, image_id, user_id,
		       datetime, created_at, updated_at
		FROM events WHERE id = $1`

	e := &model.Event{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&e.ID, &e.Name, &e.Description, &e.Location, &e.Image, &e.ImageID,
		&e.UserID, &e.DateTime, &e.CreatedAt, &e.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return e, nil
}

// FindView mengambil event beserta data pembuatnya (tanpa booking).
func (r *EventRepository) FindView(ctx context.Context, id int64) (*model.EventView, error) {
	query := `SELECT ` + eventColumns + `, ` + userPublicColumns + `
		FROM events e JOIN users u ON u.id = e.user_id
		WHERE e.id = $1`

	v, err := scanEventWithUser(r.db.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// List mengembalikan event beserta pembuatnya, sudah terfilter & terpaginate.
func (r *EventRepository) List(ctx context.Context, filter EventFilter) ([]model.EventView, error) {
	query := `SELECT ` + eventColumns + `, ` + userPublicColumns + `
		FROM events e JOIN users u ON u.id = e.user_id
		` + eventWhere + `
		ORDER BY e.id
		LIMIT $2 OFFSET $3`

	rows, err := r.db.Query(ctx, query, filter.Search, filter.Limit, filter.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]model.EventView, 0)
	for rows.Next() {
		v, err := scanEventWithUser(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, v)
	}
	return events, rows.Err()
}

func (r *EventRepository) Count(ctx context.Context, search string) (int64, error) {
	query := `SELECT COUNT(*) FROM events e ` + eventWhere
	var total int64
	err := r.db.QueryRow(ctx, query, search).Scan(&total)
	return total, err
}

func (r *EventRepository) ListByUser(ctx context.Context, userID int64) ([]model.EventView, error) {
	query := `SELECT ` + eventColumns + `, ` + userPublicColumns + `
		FROM events e JOIN users u ON u.id = e.user_id
		WHERE e.user_id = $1
		ORDER BY e.id`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]model.EventView, 0)
	for rows.Next() {
		v, err := scanEventWithUser(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, v)
	}
	return events, rows.Err()
}

func (r *EventRepository) Update(ctx context.Context, e *model.Event) error {
	const query = `
		UPDATE events
		SET name = $2, description = $3, location = $4, image = $5,
		    image_id = $6, datetime = $7, updated_at = NOW()
		WHERE id = $1
		RETURNING id, updated_at`

	err := r.db.QueryRow(ctx, query,
		e.ID, e.Name, e.Description, e.Location, e.Image, e.ImageID, e.DateTime,
	).Scan(&e.ID, &e.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (r *EventRepository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM events WHERE id = $1 RETURNING id`
	var deletedID int64
	err := r.db.QueryRow(ctx, query, id).Scan(&deletedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
