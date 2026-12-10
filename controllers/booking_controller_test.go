package controllers_test

import (
	"net/http"
	"regexp"
	"testing"

	"go-backend/config"
	"go-backend/models"
)

func bookingPayload(eventID uint, phone string) map[string]any {
	return map[string]any{
		"phoneNumber": phone,
		"eventId":     eventID,
	}
}

func seedBooking(t *testing.T, userID, eventID uint, code string) models.Booking {
	t.Helper()
	b := models.Booking{
		BookingCode: code,
		PhoneNumber: "081234567890",
		UserId:      int(userID),
		EventId:     int(eventID),
	}
	if err := config.DB.Create(&b).Error; err != nil {
		t.Fatalf("seed booking: %v", err)
	}
	return b
}

func TestCreateBooking(t *testing.T) {
	t.Run("tanpa token ditolak 401", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		e := seedEvent(t, owner.ID, "Event Booking")

		rec := doJSON(env.router, http.MethodPost, "/api/booking", "", bookingPayload(e.ID, "081234567890"))
		expectStatus(t, rec, http.StatusUnauthorized, "booking tanpa token")
	})

	t.Run("input tidak lengkap atau nomor pendek ditolak 400", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		user := seedUser(t, "booker@test.com")
		e := seedEvent(t, owner.ID, "Event Booking")

		rec := doJSON(env.router, http.MethodPost, "/api/booking", tokenFor(t, user.ID), map[string]any{
			"phoneNumber": "081234567890",
		})
		expectStatus(t, rec, http.StatusBadRequest, "booking tanpa eventId")

		rec = doJSON(env.router, http.MethodPost, "/api/booking", tokenFor(t, user.ID), bookingPayload(e.ID, "123"))
		expectStatus(t, rec, http.StatusBadRequest, "booking nomor pendek")
	})

	t.Run("event tidak ada dapat 404", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "booker@test.com")

		rec := doJSON(env.router, http.MethodPost, "/api/booking", tokenFor(t, user.ID), bookingPayload(999999, "081234567890"))
		expectStatus(t, rec, http.StatusNotFound, "booking event tidak ada")
	})

	t.Run("berhasil 201 dan kode booking sesuai format", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		user := seedUser(t, "booker@test.com")
		e := seedEvent(t, owner.ID, "Event Booking")

		rec := doJSON(env.router, http.MethodPost, "/api/booking", tokenFor(t, user.ID), bookingPayload(e.ID, "081234567890"))
		expectStatus(t, rec, http.StatusCreated, "create booking")

		booking := decodeJSON(t, rec)["booking"].(map[string]any)
		pattern := regexp.MustCompile(`^BK\d{8}E\d+U\d+$`)
		code, _ := booking["bookingCode"].(string)
		if !pattern.MatchString(code) {
			t.Errorf("bookingCode = %q, want format BKYYYYMMDDE<eventId>U<userId>", code)
		}
		if booking["userId"] != float64(user.ID) || booking["eventId"] != float64(e.ID) {
			t.Errorf("relasi booking salah: userId=%v eventId=%v", booking["userId"], booking["eventId"])
		}

		event, ok := booking["event"].(map[string]any)
		if !ok || event["name"] != "Event Booking" {
			t.Errorf("event tidak ter-preload pada response create: %v", booking["event"])
		}
		booker, ok := booking["user"].(map[string]any)
		if !ok || booker["email"] != "booker@test.com" {
			t.Errorf("user tidak ter-preload pada response create: %v", booking["user"])
		}

		var count int64
		config.DB.Model(&models.Booking{}).Count(&count)
		if count != 1 {
			t.Errorf("jumlah booking di DB = %d, want 1", count)
		}
	})

	t.Run("booking dua kali di event sama ditolak 409", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		user := seedUser(t, "booker@test.com")
		e := seedEvent(t, owner.ID, "Event Booking")

		rec := doJSON(env.router, http.MethodPost, "/api/booking", tokenFor(t, user.ID), bookingPayload(e.ID, "081234567890"))
		expectStatus(t, rec, http.StatusCreated, "booking pertama")

		rec = doJSON(env.router, http.MethodPost, "/api/booking", tokenFor(t, user.ID), bookingPayload(e.ID, "081234567891"))
		expectStatus(t, rec, http.StatusConflict, "booking kedua")
	})
}

func TestGetBookingByUser(t *testing.T) {
	t.Run("hanya booking milik user login beserta relasinya", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		booker := seedUser(t, "booker@test.com")
		other := seedUser(t, "other@test.com")
		e1 := seedEvent(t, owner.ID, "Event Satu")
		e2 := seedEvent(t, owner.ID, "Event Dua")
		seedBooking(t, booker.ID, e1.ID, "BK20260101E1U2")
		seedBooking(t, other.ID, e2.ID, "BK20260101E2U3")

		rec := doJSON(env.router, http.MethodGet, "/api/booking", tokenFor(t, booker.ID), nil)
		expectStatus(t, rec, http.StatusOK, "get booking by user")

		bookings := decodeJSON(t, rec)["booking"].([]any)
		if len(bookings) != 1 {
			t.Fatalf("jumlah booking = %d, want 1", len(bookings))
		}

		booking := bookings[0].(map[string]any)
		if booking["userId"] != float64(booker.ID) {
			t.Errorf("booking userId = %v, want %d", booking["userId"], booker.ID)
		}

		event, ok := booking["event"].(map[string]any)
		if !ok || event["name"] != "Event Satu" {
			t.Fatalf("event tidak ter-preload: %v", booking["event"])
		}
		creator, ok := event["user"].(map[string]any)
		if !ok || creator["email"] != "owner@test.com" {
			t.Errorf("pembuat event tidak ter-preload: %v", event["user"])
		}

		bookerData, ok := booking["user"].(map[string]any)
		if !ok || bookerData["email"] != "booker@test.com" {
			t.Errorf("user booking tidak ter-preload: %v", booking["user"])
		}
	})

	t.Run("tanpa booking dapat 404", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "empty@test.com")
		rec := doJSON(env.router, http.MethodGet, "/api/booking", tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusNotFound, "booking kosong")
	})

	t.Run("tanpa token 401", func(t *testing.T) {
		env := newTestEnv(t)
		rec := doJSON(env.router, http.MethodGet, "/api/booking", "", nil)
		expectStatus(t, rec, http.StatusUnauthorized, "booking tanpa token")
	})
}

func TestDeleteBooking(t *testing.T) {
	t.Run("owner berhasil membatalkan", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		user := seedUser(t, "booker@test.com")
		e := seedEvent(t, owner.ID, "Event Booking")
		b := seedBooking(t, user.ID, e.ID, "BK20260101E1U2")

		rec := doJSON(env.router, http.MethodDelete, "/api/booking/"+itoa(b.ID), tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusOK, "delete booking")

		var count int64
		config.DB.Model(&models.Booking{}).Where("id = ?", b.ID).Count(&count)
		if count != 0 {
			t.Errorf("booking masih aktif setelah delete")
		}
	})

	t.Run("user lain dapat 403", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		user := seedUser(t, "booker@test.com")
		other := seedUser(t, "other@test.com")
		e := seedEvent(t, owner.ID, "Event Booking")
		b := seedBooking(t, user.ID, e.ID, "BK20260101E1U2")

		rec := doJSON(env.router, http.MethodDelete, "/api/booking/"+itoa(b.ID), tokenFor(t, other.ID), nil)
		expectStatus(t, rec, http.StatusForbidden, "delete booking user lain")

		var count int64
		config.DB.Model(&models.Booking{}).Where("id = ?", b.ID).Count(&count)
		if count != 1 {
			t.Errorf("booking terhapus padahal bukan pemilik")
		}
	})

	t.Run("booking tidak ada dapat 404", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "booker@test.com")
		rec := doJSON(env.router, http.MethodDelete, "/api/booking/999999", tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusNotFound, "delete booking tidak ada")
	})

	t.Run("bisa booking lagi setelah dibatalkan", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		user := seedUser(t, "booker@test.com")
		e := seedEvent(t, owner.ID, "Event Booking")

		rec := doJSON(env.router, http.MethodPost, "/api/booking", tokenFor(t, user.ID), bookingPayload(e.ID, "081234567890"))
		expectStatus(t, rec, http.StatusCreated, "booking pertama")

		bookingID := decodeJSON(t, rec)["booking"].(map[string]any)["ID"].(float64)
		rec = doJSON(env.router, http.MethodDelete, "/api/booking/"+itoa(uint(bookingID)), tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusOK, "batalkan booking")

		rec = doJSON(env.router, http.MethodPost, "/api/booking", tokenFor(t, user.ID), bookingPayload(e.ID, "081234567892"))
		expectStatus(t, rec, http.StatusCreated, "booking ulang")
	})
}

func TestEventDetailIncludesBookings(t *testing.T) {
	env := newTestEnv(t)
	owner := seedUser(t, "owner@test.com")
	booker := seedUser(t, "booker@test.com")
	e := seedEvent(t, owner.ID, "Event Detail")
	b := seedBooking(t, booker.ID, e.ID, "BK20260101E1U2")

	rec := doJSON(env.router, http.MethodGet, "/api/events/"+itoa(e.ID), "", nil)
	expectStatus(t, rec, http.StatusOK, "detail event")

	event := decodeJSON(t, rec)["event"].(map[string]any)
	creator, ok := event["user"].(map[string]any)
	if !ok || creator["email"] != "owner@test.com" {
		t.Errorf("pembuat event tidak ter-preload: %v", event["user"])
	}

	list, ok := event["listBooking"].([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("listBooking = %v, want 1 item", event["listBooking"])
	}

	booking := list[0].(map[string]any)
	if booking["bookingCode"] != b.BookingCode {
		t.Errorf("bookingCode = %v, want %s", booking["bookingCode"], b.BookingCode)
	}
	bookerData, ok := booking["user"].(map[string]any)
	if !ok || bookerData["email"] != "booker@test.com" {
		t.Errorf("user booking tidak ter-preload: %v", booking["user"])
	}
}
