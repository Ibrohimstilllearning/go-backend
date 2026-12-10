package models

import "gorm.io/gorm"

type Booking struct {
	gorm.Model
	BookingCode string `json:"bookingCode"`
	PhoneNumber string `json:"phoneNumber"`
	UserId      int    `json:"userId" gorm:"uniqueIndex:idx_booking_user_event,where:deleted_at IS NULL"`
	User        User   `gorm:"foreignKey:UserId" json:"user"`
	EventId     int    `json:"eventId" gorm:"uniqueIndex:idx_booking_user_event,where:deleted_at IS NULL"`
	Event       Event  `gorm:"foreignKey:EventId" json:"event"`
}
