package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-backend/internal/model"
)

// ---------------------------------------------------------------------------
// CRUD: Create
// ---------------------------------------------------------------------------

func TestCreateEvent(t *testing.T) {
	t.Run("menolak request tanpa token", func(t *testing.T) {
		env := newTestEnv(t)
		body, ctype := multipartBody(t, map[string]string{"name": "x"}, true)

		req := httptest.NewRequest(http.MethodPost, "/api/events", body)
		req.Header.Set("Content-Type", ctype)
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusUnauthorized, "create tanpa token")
	})

	t.Run("berhasil menyimpan event beserta image", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "creator@test.com")
		body, ctype := multipartBody(t, map[string]string{
			"name":        "Konser Amal",
			"description": "Konser untuk amal",
			"location":    "Jakarta",
			"datetime":    "2026-12-31T20:00:00Z",
		}, true)

		req := httptest.NewRequest(http.MethodPost, "/api/events", body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusCreated, "create event")

		event, ok := decodeJSON(t, rec)["event"].(map[string]any)
		if !ok {
			t.Fatalf("respons tidak berisi object event")
		}
		if event["name"] != "Konser Amal" || event["location"] != "Jakarta" {
			t.Errorf("event = %v", event)
		}
		if event["image"] != fakeImageURL || event["imageId"] != fakeFileID {
			t.Errorf("image tidak tersimpan: %v", event)
		}
		if event["userId"] != float64(user.ID) {
			t.Errorf("userId = %v, want %d", event["userId"], user.ID)
		}

		uploads, _ := env.ik.snapshot()
		if uploads != 1 {
			t.Errorf("upload imagekit dipanggil %d kali, want 1", uploads)
		}
		if count := countRows(t, env, "events"); count != 1 {
			t.Errorf("jumlah event di DB = %d, want 1", count)
		}
	})

	t.Run("menerima alias dateTimeStr", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "alias@test.com")
		body, ctype := multipartBody(t, map[string]string{
			"name":        "Alias Tanggal",
			"description": "d",
			"location":    "L",
			"dateTimeStr": "2026-12-31T20:00:00Z",
		}, true)

		req := httptest.NewRequest(http.MethodPost, "/api/events", body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusCreated, "create dengan alias dateTimeStr")

		var got model.Event
		err := env.pool.QueryRow(context.Background(),
			`SELECT id, name, description, location, image, image_id, user_id, datetime, created_at, updated_at FROM events WHERE name = $1`,
			"Alias Tanggal").Scan(&got.ID, &got.Name, &got.Description, &got.Location,
			&got.Image, &got.ImageID, &got.UserID, &got.DateTime, &got.CreatedAt, &got.UpdatedAt)
		if err != nil {
			t.Fatalf("event tidak tersimpan: %v", err)
		}
		if want := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC); !got.DateTime.Equal(want) {
			t.Errorf("datetime = %v, want %v", got.DateTime, want)
		}
	})

	t.Run("menolak request tanpa file image", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "noimage@test.com")
		body, ctype := multipartBody(t, map[string]string{"name": "Tanpa Gambar"}, false)

		req := httptest.NewRequest(http.MethodPost, "/api/events", body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusBadRequest, "create tanpa image")
	})
}

// ---------------------------------------------------------------------------
// CRUD: Read
// ---------------------------------------------------------------------------

func TestGetEvents(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, env, "reader@test.com")
	seedEvent(t, env, user.ID, "Event A")
	seedEvent(t, env, user.ID, "Event B")

	rec := doJSON(env.router, http.MethodGet, "/api/events", "", nil)
	expectStatus(t, rec, http.StatusOK, "get events")

	events, ok := decodeJSON(t, rec)["event"].([]any)
	if !ok || len(events) != 2 {
		t.Fatalf("respons event = %v, want 2 item", decodeJSON(t, rec)["event"])
	}
}

func TestGetEventsSearch(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, env, "searcher@test.com")
	seedEvent(t, env, user.ID, "Konser Amal")
	seedEvent(t, env, user.ID, "Workshop Golang")
	other := seedEvent(t, env, user.ID, "Lainnya")
	if _, err := env.pool.Exec(context.Background(),
		`UPDATE events SET description = $1 WHERE id = $2`, "Belajar MUSIK bersama", other.ID); err != nil {
		t.Fatalf("update deskripsi: %v", err)
	}

	t.Run("cari berdasarkan name", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?search=konser", "", nil)
		expectStatus(t, rec, http.StatusOK, "search name")
		events := decodeJSON(t, rec)["event"].([]any)
		if len(events) != 1 || events[0].(map[string]any)["name"] != "Konser Amal" {
			t.Errorf("hasil search name = %v", events)
		}
	})

	t.Run("cari description tanpa peduli huruf besar/kecil", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?search=musik", "", nil)
		expectStatus(t, rec, http.StatusOK, "search description")
		events := decodeJSON(t, rec)["event"].([]any)
		if len(events) != 1 || events[0].(map[string]any)["name"] != "Lainnya" {
			t.Errorf("hasil search description = %v", events)
		}
	})

	t.Run("wildcard dari user tidak mencocokkan semua data", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?search=%25", "", nil)
		expectStatus(t, rec, http.StatusOK, "search wildcard")
		if events := decodeJSON(t, rec)["event"].([]any); len(events) != 0 {
			t.Errorf("search %% mengembalikan %d event, want 0", len(events))
		}
	})
}

func TestGetEventsPagination(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, env, "pager@test.com")
	for i := 0; i < 7; i++ {
		seedEvent(t, env, user.ID, "Konser "+strconv.Itoa(i))
	}

	t.Run("page dan meta pagination", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?page=2&limit=3", "", nil)
		expectStatus(t, rec, http.StatusOK, "pagination")
		resp := decodeJSON(t, rec)
		if got := len(resp["event"].([]any)); got != 3 {
			t.Errorf("jumlah event page 2 = %d, want 3", got)
		}
		meta := resp["meta"].(map[string]any)
		want := map[string]float64{"page": 2, "limit": 3, "total": 7, "total_page": 3}
		for key, val := range want {
			if meta[key] != val {
				t.Errorf("meta[%s] = %v, want %v", key, meta[key], val)
			}
		}
	})

	t.Run("page/limit tidak valid pakai default", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?page=0&limit=abc", "", nil)
		expectStatus(t, rec, http.StatusOK, "pagination default")
		meta := decodeJSON(t, rec)["meta"].(map[string]any)
		if meta["page"] != float64(1) || meta["limit"] != float64(10) {
			t.Errorf("meta default = %v", meta)
		}
	})

	t.Run("limit dibatasi maksimal 100", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?limit=9999", "", nil)
		expectStatus(t, rec, http.StatusOK, "pagination cap")
		if got := decodeJSON(t, rec)["meta"].(map[string]any)["limit"]; got != float64(100) {
			t.Errorf("limit = %v, want 100", got)
		}
	})

	t.Run("total mengikuti hasil filter", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?search=konser&page=2&limit=2", "", nil)
		expectStatus(t, rec, http.StatusOK, "search + pagination")
		meta := decodeJSON(t, rec)["meta"].(map[string]any)
		if meta["total"] != float64(7) || meta["total_page"] != float64(4) {
			t.Errorf("meta filter = %v", meta)
		}
	})
}

func TestGetEventsPreloadUser(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, env, "owner@test.com")
	seedEvent(t, env, user.ID, "Event A")

	rec := doJSON(env.router, http.MethodGet, "/api/events", "", nil)
	expectStatus(t, rec, http.StatusOK, "preload user")

	event := decodeJSON(t, rec)["event"].([]any)[0].(map[string]any)
	owner, ok := event["user"].(map[string]any)
	if !ok {
		t.Fatalf("respons event tidak berisi object user: %v", event)
	}
	if owner["email"] != "owner@test.com" {
		t.Errorf("email pembuat = %v", owner["email"])
	}
	if _, leaks := owner["password"]; leaks {
		t.Errorf("hash password ikut terkirim: %v", owner)
	}
}

func TestGetEventByUser(t *testing.T) {
	t.Run("tanpa token ditolak 401", func(t *testing.T) {
		env := newTestEnv(t)
		rec := doJSON(env.router, http.MethodGet, "/api/events/user", "", nil)
		expectStatus(t, rec, http.StatusUnauthorized, "event by user tanpa token")
	})

	t.Run("hanya event milik user yang login", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, env, "owner@test.com")
		other := seedUser(t, env, "other@test.com")
		seedEvent(t, env, owner.ID, "Milik Owner 1")
		seedEvent(t, env, owner.ID, "Milik Owner 2")
		seedEvent(t, env, other.ID, "Milik Orang Lain")

		rec := doJSON(env.router, http.MethodGet, "/api/events/user", tokenFor(t, owner.ID), nil)
		expectStatus(t, rec, http.StatusOK, "event by user")
		events := decodeJSON(t, rec)["event"].([]any)
		if len(events) != 2 {
			t.Fatalf("jumlah event = %d, want 2", len(events))
		}
		for _, raw := range events {
			event := raw.(map[string]any)
			if event["userId"] != float64(owner.ID) {
				t.Errorf("event userId = %v, want %d", event["userId"], owner.ID)
			}
			user := event["user"].(map[string]any)
			if user["email"] != "owner@test.com" {
				t.Errorf("email user = %v", user["email"])
			}
			if _, leaks := user["password"]; leaks {
				t.Errorf("password ikut terkirim: %v", user)
			}
		}
	})

	t.Run("user tanpa event dapat 404", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "empty@test.com")
		rec := doJSON(env.router, http.MethodGet, "/api/events/user", tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusNotFound, "event by user kosong")
	})
}

func TestGetEventByID(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, env, "reader@test.com")
	e := seedEvent(t, env, user.ID, "Event A")

	t.Run("ditemukan", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events/"+itoa(e.ID), "", nil)
		expectStatus(t, rec, http.StatusOK, "get event by id")
		event := decodeJSON(t, rec)["event"].(map[string]any)
		if event["name"] != "Event A" {
			t.Errorf("name = %v", event["name"])
		}
	})

	t.Run("tidak ditemukan", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events/999999", "", nil)
		expectStatus(t, rec, http.StatusNotFound, "get event tidak ada")
	})
}

// ---------------------------------------------------------------------------
// CRUD: Update
// ---------------------------------------------------------------------------

func TestUpdateEvent(t *testing.T) {
	t.Run("update field tanpa mengganti image", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "updater@test.com")
		e := seedEvent(t, env, user.ID, "Lama")
		body, ctype := multipartBody(t, map[string]string{
			"name":        "Baru",
			"description": "Deskripsi baru",
			"location":    "Bandung",
			"dateTimeStr": "2027-01-01T10:00:00Z",
		}, false)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusOK, "update event")
		got, err := env.events.FindByID(context.Background(), e.ID)
		if err != nil {
			t.Fatalf("ambil event: %v", err)
		}
		if got.Name != "Baru" || got.Location != "Bandung" {
			t.Errorf("event tidak ter-update: name=%q location=%q", got.Name, got.Location)
		}
		if got.Image != "https://old.test/old.png" {
			t.Errorf("image berubah padahal tidak upload baru: %q", got.Image)
		}
	})

	t.Run("ganti image: upload baru lalu hapus image lama", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "updater@test.com")
		e := seedEvent(t, env, user.ID, "Dengan Gambar")
		body, ctype := multipartBody(t, map[string]string{"name": "Dengan Gambar Baru"}, true)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusOK, "update dengan image")
		got, _ := env.events.FindByID(context.Background(), e.ID)
		if got.Image != fakeImageURL || got.ImageID != fakeFileID {
			t.Errorf("image tidak ter-update: %q %q", got.Image, got.ImageID)
		}
		uploads, deletes := env.ik.snapshot()
		if uploads != 1 || len(deletes) != 1 || deletes[0] != "old-file-id" {
			t.Errorf("upload/delete = %d/%v", uploads, deletes)
		}
	})

	t.Run("upload gagal: image lama tidak dihapus", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "updater@test.com")
		e := seedEvent(t, env, user.ID, "Gagal Upload")
		env.ik.failUpload = true
		body, ctype := multipartBody(t, map[string]string{"name": "Gagal Upload"}, true)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusInternalServerError, "update upload gagal")
		got, _ := env.events.FindByID(context.Background(), e.ID)
		if got.Image != "https://old.test/old.png" || got.ImageID != "old-file-id" {
			t.Errorf("image lama rusak: %q %q", got.Image, got.ImageID)
		}
		_, deletes := env.ik.snapshot()
		if len(deletes) != 0 {
			t.Errorf("image lama dihapus padahal upload gagal: %v", deletes)
		}
	})

	t.Run("menerima field datetime pada update", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "updater@test.com")
		e := seedEvent(t, env, user.ID, "Lama")
		body, ctype := multipartBody(t, map[string]string{"datetime": "2027-02-02T08:30:00Z"}, false)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusOK, "update dengan datetime")
		got, _ := env.events.FindByID(context.Background(), e.ID)
		if want := time.Date(2027, 2, 2, 8, 30, 0, 0, time.UTC); !got.DateTime.Equal(want) {
			t.Errorf("datetime = %v, want %v", got.DateTime, want)
		}
	})

	t.Run("format datetime salah ditolak 400 tanpa mengubah data", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "updater@test.com")
		e := seedEvent(t, env, user.ID, "Lama")
		body, ctype := multipartBody(t, map[string]string{
			"name": "Harusnya Tidak Tersimpan", "datetime": "31-12-2026",
		}, false)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusBadRequest, "update datetime invalid")
		got, _ := env.events.FindByID(context.Background(), e.ID)
		if got.Name != "Lama" {
			t.Errorf("data berubah padahal request ditolak: %q", got.Name)
		}
	})

	t.Run("event tidak ditemukan", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "updater@test.com")
		body, ctype := multipartBody(t, map[string]string{"name": "X"}, false)
		req := httptest.NewRequest(http.MethodPut, "/api/events/999999", body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)
		expectStatus(t, rec, http.StatusNotFound, "update event tidak ada")
	})

	t.Run("user lain tidak boleh update", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, env, "owner@test.com")
		other := seedUser(t, env, "other@test.com")
		e := seedEvent(t, env, owner.ID, "Milik Owner")
		body, ctype := multipartBody(t, map[string]string{"name": "Diubah Orang Lain"}, false)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, other.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)
		expectStatus(t, rec, http.StatusForbidden, "update event milik user lain")

		got, _ := env.events.FindByID(context.Background(), e.ID)
		if got.Name != "Milik Owner" {
			t.Errorf("event tetap berubah oleh user lain: %q", got.Name)
		}
	})
}

// ---------------------------------------------------------------------------
// CRUD: Delete
// ---------------------------------------------------------------------------

func TestDeleteEvent(t *testing.T) {
	t.Run("owner berhasil menghapus beserta gambar di ImageKit", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "deleter@test.com")
		e := seedEvent(t, env, user.ID, "Akan Dihapus")

		rec := doJSON(env.router, http.MethodDelete, "/api/events/"+itoa(e.ID), tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusOK, "delete event")

		if count := countRows(t, env, "events"); count != 0 {
			t.Errorf("event masih ada di DB setelah delete")
		}
		_, deletes := env.ik.snapshot()
		if len(deletes) != 1 || deletes[0] != "old-file-id" {
			t.Errorf("file ImageKit dihapus = %v", deletes)
		}
	})

	t.Run("event tanpa gambar tidak memanggil ImageKit", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "deleter@test.com")
		e := seedEvent(t, env, user.ID, "Tanpa Gambar")
		if _, err := env.pool.Exec(context.Background(),
			`UPDATE events SET image = '', image_id = '' WHERE id = $1`, e.ID); err != nil {
			t.Fatalf("kosongkan image: %v", err)
		}

		rec := doJSON(env.router, http.MethodDelete, "/api/events/"+itoa(e.ID), tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusOK, "delete event tanpa gambar")
		_, deletes := env.ik.snapshot()
		if len(deletes) != 0 {
			t.Errorf("ImageKit delete dipanggil padahal tidak ada gambar: %v", deletes)
		}
	})

	t.Run("gagal hapus file ImageKit: 500 dan event tetap ada", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "deleter@test.com")
		e := seedEvent(t, env, user.ID, "Gagal Hapus Gambar")
		env.ik.failDelete = true

		rec := doJSON(env.router, http.MethodDelete, "/api/events/"+itoa(e.ID), tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusInternalServerError, "delete imagekit gagal")
		if count := countRows(t, env, "events"); count != 1 {
			t.Errorf("event terhapus padahal gagal hapus file ImageKit")
		}
	})

	t.Run("user lain mendapat 403", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, env, "owner@test.com")
		other := seedUser(t, env, "other@test.com")
		e := seedEvent(t, env, owner.ID, "Milik Owner")

		rec := doJSON(env.router, http.MethodDelete, "/api/events/"+itoa(e.ID), tokenFor(t, other.ID), nil)
		expectStatus(t, rec, http.StatusForbidden, "delete event milik orang lain")
	})

	t.Run("tidak ditemukan", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "deleter@test.com")
		rec := doJSON(env.router, http.MethodDelete, "/api/events/999999", tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusNotFound, "delete event tidak ada")
	})
}

// ---------------------------------------------------------------------------
// Auth
// ---------------------------------------------------------------------------

func TestAuthFlow(t *testing.T) {
	t.Run("register lalu login berhasil", func(t *testing.T) {
		env := newTestEnv(t)
		rec := doJSON(env.router, http.MethodPost, "/api/auth/register", "", map[string]string{
			"name": "Budi", "email": "budi@test.com", "password": "secret123",
		})
		expectStatus(t, rec, http.StatusCreated, "register")

		rec = doJSON(env.router, http.MethodPost, "/api/auth/login", "", map[string]string{
			"email": "budi@test.com", "password": "secret123",
		})
		expectStatus(t, rec, http.StatusOK, "login")

		var resp struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode login: %v", err)
		}
		if resp.Token == "" {
			t.Fatalf("token kosong pada respons login: %q", rec.Body.String())
		}
	})

	t.Run("login password salah ditolak tanpa token", func(t *testing.T) {
		env := newTestEnv(t)
		doJSON(env.router, http.MethodPost, "/api/auth/register", "", map[string]string{
			"name": "Budi", "email": "budi@test.com", "password": "secret123",
		})
		rec := doJSON(env.router, http.MethodPost, "/api/auth/login", "", map[string]string{
			"email": "budi@test.com", "password": "wrong-password",
		})
		expectStatus(t, rec, http.StatusUnauthorized, "login password salah")
		if strings.Contains(rec.Body.String(), `"token"`) {
			t.Errorf("respons password salah membocorkan token: %q", rec.Body.String())
		}
	})

	t.Run("/auth/me mengembalikan user dari token", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, env, "me@test.com")
		rec := doJSON(env.router, http.MethodGet, "/api/auth/me", tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusOK, "get current user")
		u := decodeJSON(t, rec)["user"].(map[string]any)
		if u["email"] != user.Email {
			t.Errorf("email = %v, want %s", u["email"], user.Email)
		}
	})

	t.Run("token tidak valid ditolak 401", func(t *testing.T) {
		env := newTestEnv(t)
		rec := doJSON(env.router, http.MethodGet, "/api/auth/me", "ini-bukan-jwt", nil)
		expectStatus(t, rec, http.StatusUnauthorized, "token tidak valid")
	})
}

