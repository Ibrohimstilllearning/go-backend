package model

import "time"

type Booking struct {
	ID          int64     `json:"id"`
	BookingCode string    `json:"bookingCode"`
	PhoneNumber string    `json:"phoneNumber"`
	UserID      int64     `json:"userId"`
	EventID     int64     `json:"eventId"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
