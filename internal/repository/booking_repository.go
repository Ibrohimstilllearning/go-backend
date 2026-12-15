package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-backend/internal/model"
)

type BookingRepository struct {
	db *pgxpool.Pool
}

func NewBookingRepository(db *pgxpool.Pool) *BookingRepository {
	return &BookingRepository{db: db}
}

func (r *BookingRepository) Create(ctx context.Context, b *model.Booking) error {
	const query = `
		INSERT INTO bookings (booking_code, phone_number, user_id, event_id)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at`

	err := r.db.QueryRow(ctx, query, b.BookingCode, b.PhoneNumber, b.UserID, b.EventID).
		Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt)
	if isUniqueViolation(err) {
		return ErrConflict
	}
	return err
}

// ExistsByUserAndEvent dipakai untuk memberi response 409 yang ramah sebelum
// menulis ke database; constraint unik tetap menjadi garda terakhir di Create.
func (r *BookingRepository) ExistsByUserAndEvent(ctx context.Context, userID, eventID int64) (bool, error) {
	const query = `SELECT EXISTS(SELECT 1 FROM bookings WHERE user_id = $1 AND event_id = $2)`
	var exists bool
	err := r.db.QueryRow(ctx, query, userID, eventID).Scan(&exists)
	return exists, err
}

func (r *BookingRepository) FindByID(ctx context.Context, id int64) (*model.Booking, error) {
	const query = `
		SELECT id, booking_code, phone_number, user_id, event_id, created_at, updated_at
		FROM bookings WHERE id = $1`

	b := &model.Booking{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&b.ID, &b.BookingCode, &b.PhoneNumber, &b.UserID, &b.EventID,
		&b.CreatedAt, &b.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return b, nil
}

// ListByEvent mengembalikan booking beserta pemesannya untuk detail event.
func (r *BookingRepository) ListByEvent(ctx context.Context, eventID int64) ([]model.BookingView, error) {
	query := `SELECT ` + bookingColumns + `, ` + bookingUserColumns + `
		FROM bookings b JOIN users bu ON bu.id = b.user_id
		WHERE b.event_id = $1
		ORDER BY b.id`

	rows, err := r.db.Query(ctx, query, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bookings := make([]model.BookingView, 0)
	for rows.Next() {
		v, err := scanBookingWithUser(rows)
		if err != nil {
			return nil, err
		}
		bookings = append(bookings, v)
	}
	return bookings, rows.Err()
}

// FindViewByID mengambil satu booking lengkap dengan pemesan, event, dan pembuat event.
func (r *BookingRepository) FindViewByID(ctx context.Context, id int64) (*model.BookingView, error) {
	query := `SELECT ` + bookingColumns + `, ` + bookingUserColumns + `,
		` + eventColumns + `, ` + eventOwnerColumns + `
		FROM bookings b
		JOIN users bu ON bu.id = b.user_id
		JOIN events e ON e.id = b.event_id
		JOIN users eu ON eu.id = e.user_id
		WHERE b.id = $1`

	v, err := scanBookingWithEvent(r.db.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ListByUser mengembalikan booking beserta pemesan, event, dan pembuat event.
func (r *BookingRepository) ListByUser(ctx context.Context, userID int64) ([]model.BookingView, error) {
	query := `SELECT ` + bookingColumns + `, ` + bookingUserColumns + `,
		` + eventColumns + `, ` + eventOwnerColumns + `
		FROM bookings b
		JOIN users bu ON bu.id = b.user_id
		JOIN events e ON e.id = b.event_id
		JOIN users eu ON eu.id = e.user_id
		WHERE b.user_id = $1
		ORDER BY b.id`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bookings := make([]model.BookingView, 0)
	for rows.Next() {
		v, err := scanBookingWithEvent(rows)
		if err != nil {
			return nil, err
		}
		bookings = append(bookings, v)
	}
	return bookings, rows.Err()
}

func (r *BookingRepository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM bookings WHERE id = $1 RETURNING id`
	var deletedID int64
	err := r.db.QueryRow(ctx, query, id).Scan(&deletedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
