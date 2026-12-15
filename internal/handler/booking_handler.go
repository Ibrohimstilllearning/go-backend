package handler

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"go-backend/internal/model"
	"go-backend/internal/repository"
)

type BookingInput struct {
	PhoneNumber string `json:"phoneNumber" binding:"required,min=8,max=20"`
	EventID     int64  `json:"eventId" binding:"required"`
}

func (d Deps) CreateBooking(c *gin.Context) {
	userID, ok := userIDFrom(c)
	if !ok {
		unauthorized(c)
		return
	}

	var input BookingInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if _, err := d.Events.FindByID(c.Request.Context(), input.EventID); errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Event not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check event"})
		return
	}

	exists, err := d.Bookings.ExistsByUserAndEvent(c.Request.Context(), userID, input.EventID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check booking"})
		return
	}
	if exists {
		c.JSON(http.StatusConflict, gin.H{"error": "Anda sudah booking event ini"})
		return
	}

	booking := &model.Booking{
		// Format: BK + tanggal booking + E + event ID + U + user ID.
		BookingCode: fmt.Sprintf("BK%sE%dU%d", time.Now().Format("20060102"), input.EventID, userID),
		PhoneNumber: input.PhoneNumber,
		UserID:      userID,
		EventID:     input.EventID,
	}
	if err := d.Bookings.Create(c.Request.Context(), booking); err != nil {
		if repository.IsConflict(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "Anda sudah booking event ini"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create booking"})
		return
	}

	// Kembalikan booking yang sudah ter-preload supaya respons tidak berisi
	// objek user/event kosong.
	view, err := d.Bookings.FindViewByID(c.Request.Context(), booking.ID)
	if err != nil {
		view = &model.BookingView{
			ID: booking.ID, BookingCode: booking.BookingCode, PhoneNumber: booking.PhoneNumber,
			UserID: booking.UserID, EventID: booking.EventID, CreatedAt: booking.CreatedAt,
		}
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Berhasil daftar event", "booking": view})
}

func (d Deps) GetBookingByUser(c *gin.Context) {
	userID, ok := userIDFrom(c)
	if !ok {
		unauthorized(c)
		return
	}

	bookings, err := d.Bookings.ListByUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load bookings"})
		return
	}
	if len(bookings) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Booking not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Data Shown!", "booking": bookings})
}

func (d Deps) DeleteBooking(c *gin.Context) {
	userID, ok := userIDFrom(c)
	if !ok {
		unauthorized(c)
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Booking not found"})
		return
	}

	booking, err := d.Bookings.FindByID(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Booking not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if booking.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "Anda tidak bisa menghapus booking user lain"})
		return
	}

	if err := d.Bookings.Delete(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete booking"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Booking deleted"})
}
