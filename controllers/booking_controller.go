package controllers

import (
	"errors"
	"fmt"
	"go-backend/config"
	"go-backend/models"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type BookingInput struct {
	PhoneNumber string `json:"phoneNumber" binding:"required,min=8,max=20"`
	EventId     int    `json:"eventId" binding:"required"`
}

func CreateBooking(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}
	uid, ok := userID.(int)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}

	var input BookingInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error" : err.Error(),
		})
		return
	}

	//pastikan event yang dibooking memang ada
	if err := config.DB.First(&models.Event{}, input.EventId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"error" : "Event not found",
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error" : "Failed to check event",
			})
		}
		return
	}

	//satu user hanya boleh booking satu kali per event
	var existing models.Booking
	errCheck := config.DB.Where("user_id = ? AND event_id = ?", uid, input.EventId).First(&existing).Error
	if errCheck == nil {
		c.JSON(http.StatusConflict, gin.H{
			"error" : "Anda sudah booking event ini",
		})
		return
	}
	if !errors.Is(errCheck, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to check booking",
		})
		return
	}

	booking := models.Booking{
		//format: BK + tanggal booking + E + event ID + U + user ID
		BookingCode: fmt.Sprintf("BK%sE%dU%d", time.Now().Format("20060102"), input.EventId, uid),
		PhoneNumber: input.PhoneNumber,
		UserId:      uid,
		EventId:     input.EventId,
	}

	if err := config.DB.Create(&booking).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to create booking",
		})
		return
	}

	//isi relasi supaya response tidak berisi objek user/event kosong
	config.DB.
		Preload("User", selectUserSafe).
		Preload("Event").
		Preload("Event.User", selectUserSafe).
		First(&booking, booking.ID)

	c.JSON(http.StatusCreated, gin.H{
		"message" : "Berhasil daftar event",
		"booking" : booking,
	})
}

func GetBookingByUser(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}
	uid, ok := userID.(int)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}

	var bookings []models.Booking
	err := config.DB.
		Preload("User", selectUserSafe).
		Preload("Event").
		Preload("Event.User", selectUserSafe).
		Where("user_id = ?", uid).
		Find(&bookings).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to load bookings",
		})
		return
	}

	if len(bookings) == 0 {
		c.JSON(http.StatusNotFound, gin.H{
			"error" : "Booking not found",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message" : "Data Shown!",
		"booking" : bookings,
	})
}

func DeleteBooking(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}
	uid, ok := userID.(int)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}

	paramsId := c.Param("id")

	var booking models.Booking
	bookingData := config.DB.First(&booking, paramsId)
	if bookingData.Error != nil {
		if errors.Is(bookingData.Error, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"error" : "Booking not found",
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error" : bookingData.Error.Error(),
			})
		}
		return
	}

	//hanya pemilik booking yang boleh membatalkan
	if booking.UserId != uid {
		c.JSON(http.StatusForbidden, gin.H{
			"error" : "Anda tidak bisa menghapus booking user lain",
		})
		return
	}

	if err := config.DB.Delete(&booking).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to delete booking",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message" : "Booking deleted",
	})
}
