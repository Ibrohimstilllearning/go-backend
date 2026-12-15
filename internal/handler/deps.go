package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"go-backend/internal/config"
	"go-backend/internal/repository"
)

// Deps dikirim ke seluruh handler lewat route.New. Injeksi ini membuat
// handler mudah diuji dengan database pengujian tanpa global state.
type Deps struct {
	Config   *config.Config
	Users    *repository.UserRepository
	Events   *repository.EventRepository
	Bookings *repository.BookingRepository
}

// userIDFrom mengambil ID yang disimpan middleware RequiredAuth.
func userIDFrom(c *gin.Context) (int64, bool) {
	raw, exists := c.Get("userID")
	if !exists {
		return 0, false
	}
	switch id := raw.(type) {
	case int64:
		return id, true
	case int:
		return int64(id), true
	default:
		return 0, false
	}
}

func unauthorized(c *gin.Context) {
	c.JSON(401, gin.H{"error": "Unauthorized"})
}

func parseID(c *gin.Context, param string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(param), 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}
