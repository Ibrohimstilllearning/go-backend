package model

import "time"

// DTO untuk response yang sudah memiliki relasi. DTO dipisah dari entitas supaya
// tidak ada recursive JSON (User -> Events -> User -> ...).

type UserPublic struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type EventView struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Location    string        `json:"location"`
	Image       string        `json:"image"`
	ImageID     string        `json:"imageId"`
	UserID      int64         `json:"userId"`
	DateTime    time.Time     `json:"datetime"`
	CreatedAt   time.Time     `json:"createdAt"`
	UpdatedAt   time.Time     `json:"updatedAt"`
	User        UserPublic    `json:"user"`
	Bookings    []BookingView `json:"listBooking"`
}

type BookingView struct {
	ID          int64      `json:"id"`
	BookingCode string     `json:"bookingCode"`
	PhoneNumber string     `json:"phoneNumber"`
	UserID      int64      `json:"userId"`
	EventID     int64      `json:"eventId"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	User        UserPublic `json:"user"`
	Event       *EventView `json:"event,omitempty"`
}
