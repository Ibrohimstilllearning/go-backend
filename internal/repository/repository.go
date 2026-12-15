package repository

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrNotFound dikembalikan ketika query tidak menemukan baris.
	ErrNotFound = errors.New("repository: data tidak ditemukan")
	// ErrConflict dikembalikan ketika constraint unik terlanggar (mis. booking ganda).
	ErrConflict = errors.New("repository: data sudah ada")
)

// IsConflict melaporkan apakah error berasal dari pelanggaran constraint unik.
func IsConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.Is(err, ErrConflict) || (errors.As(err, &pgErr) && pgErr.Code == "23505")
}
