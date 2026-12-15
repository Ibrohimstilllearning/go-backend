package repository

import (
	"go-backend/internal/model"
)

// scanner adalah subset pgx.Row / pgx.CollectableRow yang dibutuhkan helper
// scan di bawah ini.
type scanner interface {
	Scan(dest ...any) error
}

const (
	eventColumns = `e.id, e.name, e.description, e.location, e.image, e.image_id,
		e.user_id, e.datetime, e.created_at, e.updated_at`
	userPublicColumns  = `u.id, u.name, u.email`
	bookingColumns     = `b.id, b.booking_code, b.phone_number, b.user_id, b.event_id, b.created_at, b.updated_at`
	bookingUserColumns = `bu.id, bu.name, bu.email`
	eventOwnerColumns  = `eu.id, eu.name, eu.email`
)

func scanEventWithUser(s scanner) (model.EventView, error) {
	var v model.EventView
	err := s.Scan(
		&v.ID, &v.Name, &v.Description, &v.Location, &v.Image, &v.ImageID,
		&v.UserID, &v.DateTime, &v.CreatedAt, &v.UpdatedAt,
		&v.User.ID, &v.User.Name, &v.User.Email,
	)
	if err != nil {
		return model.EventView{}, err
	}
	if v.Bookings == nil {
		v.Bookings = []model.BookingView{}
	}
	return v, nil
}

func scanBookingWithUser(s scanner) (model.BookingView, error) {
	var v model.BookingView
	err := s.Scan(
		&v.ID, &v.BookingCode, &v.PhoneNumber, &v.UserID, &v.EventID,
		&v.CreatedAt, &v.UpdatedAt,
		&v.User.ID, &v.User.Name, &v.User.Email,
	)
	if err != nil {
		return model.BookingView{}, err
	}
	return v, nil
}

// scanBookingWithEvent dipakai endpoint booking: tiap booking ikut membawa
// event beserta pembuatnya. Bookings pada event sengaja dikosongkan supaya
// tidak terjadi recursive JSON.
func scanBookingWithEvent(s scanner) (model.BookingView, error) {
	var v model.BookingView
	var event model.EventView
	err := s.Scan(
		&v.ID, &v.BookingCode, &v.PhoneNumber, &v.UserID, &v.EventID,
		&v.CreatedAt, &v.UpdatedAt,
		&v.User.ID, &v.User.Name, &v.User.Email,
		&event.ID, &event.Name, &event.Description, &event.Location,
		&event.Image, &event.ImageID, &event.UserID, &event.DateTime,
		&event.CreatedAt, &event.UpdatedAt,
		&event.User.ID, &event.User.Name, &event.User.Email,
	)
	if err != nil {
		return model.BookingView{}, err
	}
	event.Bookings = []model.BookingView{}
	v.Event = &event
	return v, nil
}
