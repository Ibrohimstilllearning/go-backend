package models

import (
	"time"

	"gorm.io/gorm"
)

type Event struct {
	gorm.Model
	Name string `json:"name" binding:"required"`
	Description string `json:"description" binding:"required"`
	Location string `json:"location" binding:"required"`
	Image string `json:"image"`
	ImageID string `json:"imageId"`
	UserId int `json:"userId"`
	User User `gorm:"foreignKey:UserId" json:"user"`
	Booking []Booking `gorm:"foreignKey:EventId" json:"listBooking"`
	DateTime time.Time `json:"datetime" binding:"required"`
}

var events []Event = []Event{}

//saving event
func (e Event) Save() {
	events = append(events, e)
}

//show(GET) all event
func GetAllEvent() []Event {
	return events
}