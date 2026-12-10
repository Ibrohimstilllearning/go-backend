package controllers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/imagekit-developer/imagekit-go/v2"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-backend/config"
	"go-backend/controllers"
	"go-backend/middleware"
	"go-backend/models"
)

const (
	testJWTSecret = "test-secret"
	fakeImageURL  = "https://ik.test/fake-image.png"
	fakeFileID    = "fake-file-id"
)

// ---------------------------------------------------------------------------
// fake ImageKit API
// ---------------------------------------------------------------------------

type fakeImageKit struct {
	mu           sync.Mutex
	uploads      int
	deletes      []string
	failUpload   bool
	failDelete   bool
	server       *httptest.Server
	lastForm     map[string][]string
	lastUploadAt time.Time
}

func newFakeImageKit(t *testing.T) *fakeImageKit {
	t.Helper()

	f := &fakeImageKit{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/files/upload":
			if err := r.ParseMultipartForm(10 << 20); err == nil {
				f.lastForm = r.MultipartForm.Value
			}
			f.uploads++
			f.lastUploadAt = time.Now()
			if f.failUpload {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"message":"simulated upload failure"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"fileId":"` + fakeFileID + `",
				"url":"` + fakeImageURL + `",
				"name":"fake-image.png",
				"filePath":"/fake-image.png",
				"thumbnailUrl":"` + fakeImageURL + `"
			}`))

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/files/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/files/")
			if id == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if f.failDelete {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"message":"simulated delete failure"}`))
				return
			}
			f.deletes = append(f.deletes, id)
			w.WriteHeader(http.StatusNoContent)

		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"unexpected request"}`))
		}
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *fakeImageKit) snapshot() (uploads int, deletes []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.uploads, append([]string(nil), f.deletes...)
}

// ---------------------------------------------------------------------------
// test environment
// ---------------------------------------------------------------------------

type testEnv struct {
	router *gin.Engine
	ik     *fakeImageKit
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql.DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&models.User{}, &models.Event{}, &models.Booking{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	config.DB = db

	ik := newFakeImageKit(t)
	// imagekit-go membaca IMAGE_KIT_BASE_URL dari environment, jadi seluruh
	// request (upload & delete) diarahkan ke fake server lokal.
	t.Setenv("IMAGE_KIT_BASE_URL", ik.server.URL)
	t.Setenv("IMAGEKIT_PRIVATE_KEY", "test-private-key")
	t.Setenv("JWT_SECRET", testJWTSecret)

	return &testEnv{router: newRouter(), ik: ik}
}

func newRouter() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())

	api := r.Group("/api")
	{
		api.GET("/events", controllers.GetEvent)
		api.GET("/events/:id", controllers.GetEventById)

		api.POST("/auth/register", controllers.RegisterInput)
		api.POST("/auth/login", controllers.LoginInput)

		protected := api.Group("/")
		protected.Use(middleware.RequiredAuth())
		{
			protected.GET("/auth/me", controllers.GetCurrentUser)
			protected.GET("/events/user", controllers.GetEventByUser)
			protected.POST("/events", controllers.CreateEvent)
			protected.PUT("/events/:id", controllers.UpdateEvent)
			protected.DELETE("/events/:id", controllers.DeleteEvent)
			protected.POST("/booking", controllers.CreateBooking)
			protected.GET("/booking", controllers.GetBookingByUser)
			protected.DELETE("/booking/:id", controllers.DeleteBooking)
		}
	}

	return r
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func seedUser(t *testing.T, email string) models.User {
	t.Helper()
	u := models.User{Name: strings.Split(email, "@")[0], Email: email, Password: "x"}
	if err := config.DB.Create(&u).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return u
}

func seedEvent(t *testing.T, userID uint, name string) models.Event {
	t.Helper()
	e := models.Event{
		Name:        name,
		Description: "seed description",
		Location:    "seed location",
		DateTime:    time.Now().UTC().Truncate(time.Second),
		Image:       "https://old.test/old.png",
		ImageID:     "old-file-id",
		UserId:      int(userID),
	}
	if err := config.DB.Create(&e).Error; err != nil {
		t.Fatalf("seed event: %v", err)
	}
	return e
}

func tokenFor(t *testing.T, userID uint) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": float64(userID),
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	signed, err := tok.SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func multipartBody(t *testing.T, fields map[string]string, withImage bool) (*bytes.Buffer, string) {
	t.Helper()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	if withImage {
		fw, err := mw.CreateFormFile("image", "test.png")
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := fw.Write([]byte("fake-png-bytes")); err != nil {
			t.Fatalf("write form file: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	return &buf, mw.FormDataContentType()
}

func doJSON(r http.Handler, method, path, token string, payload any) *httptest.ResponseRecorder {
	var body *bytes.Reader
	contentType := ""
	if payload == nil {
		body = bytes.NewReader(nil)
	} else {
		raw, _ := json.Marshal(payload)
		body = bytes.NewReader(raw)
		contentType = "application/json"
	}

	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("response bukan JSON valid (status %d): %q", rec.Code, rec.Body.String())
	}
	return out
}

func getEventFromDB(t *testing.T, id uint) models.Event {
	t.Helper()
	var e models.Event
	if err := config.DB.First(&e, id).Error; err != nil {
		t.Fatalf("event id %d tidak ada di DB: %v", id, err)
	}
	return e
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, label string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: status = %d, want %d, body = %q", label, rec.Code, want, rec.Body.String())
	}
}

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
		user := seedUser(t, "creator@test.com")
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

		resp := decodeJSON(t, rec)
		event, ok := resp["event"].(map[string]any)
		if !ok {
			t.Fatalf("respons tidak berisi object event: %v", resp)
		}

		if got := event["name"]; got != "Konser Amal" {
			t.Errorf("name = %v, want Konser Amal", got)
		}
		if got := event["location"]; got != "Jakarta" {
			t.Errorf("location = %v, want Jakarta", got)
		}
		if got := event["image"]; got != fakeImageURL {
			t.Errorf("image = %v, want %s", got, fakeImageURL)
		}
		if got := event["imageId"]; got != fakeFileID {
			t.Errorf("imageId = %v, want %s", got, fakeFileID)
		}
		if got := event["userId"]; got != float64(user.ID) {
			t.Errorf("userId = %v, want %d", got, user.ID)
		}

		uploads, _ := env.ik.snapshot()
		if uploads != 1 {
			t.Errorf("upload imagekit dipanggil %d kali, want 1", uploads)
		}

		var count int64
		if err := config.DB.Model(&models.Event{}).Count(&count).Error; err != nil {
			t.Fatalf("count events: %v", err)
		}
		if count != 1 {
			t.Errorf("jumlah event di DB = %d, want 1", count)
		}
	})

	t.Run("menerima alias dateTimeStr untuk tanggal", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "alias@test.com")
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

		var got models.Event
		if err := config.DB.Where("name = ?", "Alias Tanggal").First(&got).Error; err != nil {
			t.Fatalf("event tidak tersimpan: %v", err)
		}
		want := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
		if !got.DateTime.Equal(want) {
			t.Errorf("datetime = %v, want %v", got.DateTime, want)
		}
	})

	t.Run("menolak request tanpa file image", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "noimage@test.com")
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
	user := seedUser(t, "reader@test.com")
	seedEvent(t, user.ID, "Event A")
	seedEvent(t, user.ID, "Event B")

	rec := doJSON(env.router, http.MethodGet, "/api/events", "", nil)
	expectStatus(t, rec, http.StatusOK, "get events")

	resp := decodeJSON(t, rec)
	events, ok := resp["event"].([]any)
	if !ok {
		t.Fatalf("respons tidak berisi array event: %v", resp)
	}
	if len(events) != 2 {
		t.Errorf("jumlah event = %d, want 2", len(events))
	}
}

func TestGetEventsSearch(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, "searcher@test.com")
	seedEvent(t, user.ID, "Konser Amal")
	seedEvent(t, user.ID, "Workshop Golang")
	other := seedEvent(t, user.ID, "Lainnya")
	config.DB.Model(&other).Update("description", "Belajar MUSIK bersama")

	t.Run("cari berdasarkan name", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?search=konser", "", nil)
		expectStatus(t, rec, http.StatusOK, "search name")

		events := decodeJSON(t, rec)["event"].([]any)
		if len(events) != 1 || events[0].(map[string]any)["name"] != "Konser Amal" {
			t.Errorf("hasil search name = %v, want [Konser Amal]", events)
		}
	})

	t.Run("cari berdasarkan description tanpa peduli huruf besar/kecil", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?search=musik", "", nil)
		expectStatus(t, rec, http.StatusOK, "search description")

		events := decodeJSON(t, rec)["event"].([]any)
		if len(events) != 1 || events[0].(map[string]any)["name"] != "Lainnya" {
			t.Errorf("hasil search description = %v, want [Lainnya]", events)
		}
	})

	t.Run("wildcard dari user tidak mencocokkan semua data", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?search=%25", "", nil)
		expectStatus(t, rec, http.StatusOK, "search wildcard")

		events := decodeJSON(t, rec)["event"].([]any)
		if len(events) != 0 {
			t.Errorf("search %% mengembalikan %d event, want 0", len(events))
		}
	})
}

func TestGetEventsPagination(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, "pager@test.com")
	for i := 0; i < 7; i++ {
		seedEvent(t, user.ID, "Konser "+strconv.Itoa(i))
	}

	t.Run("page dan meta pagination", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?page=2&limit=3", "", nil)
		expectStatus(t, rec, http.StatusOK, "pagination")

		resp := decodeJSON(t, rec)
		events := resp["event"].([]any)
		if len(events) != 3 {
			t.Errorf("jumlah event page 2 = %d, want 3", len(events))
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
			t.Errorf("meta default = %v, want page 1 limit 10", meta)
		}
	})

	t.Run("limit dibatasi maksimal 100", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?limit=9999", "", nil)
		expectStatus(t, rec, http.StatusOK, "pagination cap")

		meta := decodeJSON(t, rec)["meta"].(map[string]any)
		if meta["limit"] != float64(100) {
			t.Errorf("limit = %v, want 100", meta["limit"])
		}
	})

	t.Run("total mengikuti hasil filter", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events?search=konser&page=2&limit=2", "", nil)
		expectStatus(t, rec, http.StatusOK, "search + pagination")

		resp := decodeJSON(t, rec)
		if got := len(resp["event"].([]any)); got != 2 {
			t.Errorf("jumlah event = %d, want 2", got)
		}

		meta := resp["meta"].(map[string]any)
		if meta["total"] != float64(7) || meta["total_page"] != float64(4) {
			t.Errorf("meta filter = %v, want total 7 total_page 4", meta)
		}
	})
}

func TestGetEventsPreloadUser(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, "owner@test.com")
	seedEvent(t, user.ID, "Event A")

	rec := doJSON(env.router, http.MethodGet, "/api/events", "", nil)
	expectStatus(t, rec, http.StatusOK, "preload user")

	event := decodeJSON(t, rec)["event"].([]any)[0].(map[string]any)
	owner, ok := event["user"].(map[string]any)
	if !ok {
		t.Fatalf("respons event tidak berisi object user: %v", event)
	}
	if owner["email"] != "owner@test.com" {
		t.Errorf("email pembuat = %v, want owner@test.com", owner["email"])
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
		owner := seedUser(t, "owner@test.com")
		other := seedUser(t, "other@test.com")
		seedEvent(t, owner.ID, "Milik Owner 1")
		seedEvent(t, owner.ID, "Milik Owner 2")
		seedEvent(t, other.ID, "Milik Orang Lain")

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
			user, ok := event["user"].(map[string]any)
			if !ok {
				t.Fatalf("event tidak berisi data user: %v", event)
			}
			if user["email"] != "owner@test.com" {
				t.Errorf("email user = %v, want owner@test.com", user["email"])
			}
			if _, leaks := user["password"]; leaks {
				t.Errorf("password ikut terkirim: %v", user)
			}
		}
	})

	t.Run("user tanpa event dapat 404", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "empty@test.com")
		rec := doJSON(env.router, http.MethodGet, "/api/events/user", tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusNotFound, "event by user kosong")
	})
}

func TestGetEventById(t *testing.T) {
	env := newTestEnv(t)
	user := seedUser(t, "reader@test.com")
	e := seedEvent(t, user.ID, "Event A")

	t.Run("ditemukan", func(t *testing.T) {
		rec := doJSON(env.router, http.MethodGet, "/api/events/"+itoa(e.ID), "", nil)
		expectStatus(t, rec, http.StatusOK, "get event by id")

		resp := decodeJSON(t, rec)
		event := resp["event"].(map[string]any)
		if event["name"] != "Event A" {
			t.Errorf("name = %v, want Event A", event["name"])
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
		user := seedUser(t, "updater@test.com")
		e := seedEvent(t, user.ID, "Lama")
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

		got := getEventFromDB(t, e.ID)
		if got.Name != "Baru" || got.Location != "Bandung" {
			t.Errorf("event tidak ter-update: name=%q location=%q", got.Name, got.Location)
		}
		if got.Image != "https://old.test/old.png" {
			t.Errorf("image berubah padahal tidak upload baru: %q", got.Image)
		}
	})

	t.Run("ganti image: upload baru lalu hapus image lama", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "updater@test.com")
		e := seedEvent(t, user.ID, "Dengan Gambar")
		body, ctype := multipartBody(t, map[string]string{"name": "Dengan Gambar Baru"}, true)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusOK, "update dengan image")

		got := getEventFromDB(t, e.ID)
		if got.Image != fakeImageURL || got.ImageID != fakeFileID {
			t.Errorf("image tidak ter-update: image=%q imageId=%q", got.Image, got.ImageID)
		}

		uploads, deletes := env.ik.snapshot()
		if uploads != 1 {
			t.Errorf("upload dipanggil %d kali, want 1", uploads)
		}
		if len(deletes) != 1 || deletes[0] != "old-file-id" {
			t.Errorf("delete image lama = %v, want [old-file-id]", deletes)
		}
	})

	t.Run("upload gagal: image lama tidak boleh terhapus & tidak panic", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "updater@test.com")
		e := seedEvent(t, user.ID, "Gagal Upload")
		env.ik.failUpload = true

		body, ctype := multipartBody(t, map[string]string{"name": "Gagal Upload"}, true)
		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusInternalServerError, "update upload gagal")

		got := getEventFromDB(t, e.ID)
		if got.Image != "https://old.test/old.png" || got.ImageID != "old-file-id" {
			t.Errorf("image lama rusak saat upload gagal: image=%q imageId=%q", got.Image, got.ImageID)
		}

		_, deletes := env.ik.snapshot()
		if len(deletes) != 0 {
			t.Errorf("image lama dihapus padahal upload gagal: %v", deletes)
		}
	})

	t.Run("menerima field datetime pada update", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "updater@test.com")
		e := seedEvent(t, user.ID, "Lama")
		body, ctype := multipartBody(t, map[string]string{"datetime": "2027-02-02T08:30:00Z"}, false)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusOK, "update dengan field datetime")

		want := time.Date(2027, 2, 2, 8, 30, 0, 0, time.UTC)
		if got := getEventFromDB(t, e.ID); !got.DateTime.Equal(want) {
			t.Errorf("datetime = %v, want %v", got.DateTime, want)
		}
	})

	t.Run("format datetime salah ditolak 400 tanpa mengubah data", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "updater@test.com")
		e := seedEvent(t, user.ID, "Lama")
		body, ctype := multipartBody(t, map[string]string{
			"name":     "Harusnya Tidak Tersimpan",
			"datetime": "31-12-2026",
		}, false)

		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusBadRequest, "update datetime invalid")

		if got := getEventFromDB(t, e.ID); got.Name != "Lama" {
			t.Errorf("data berubah padahal request ditolak: name=%q", got.Name)
		}
	})

	t.Run("event tidak ditemukan", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "updater@test.com")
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
		owner := seedUser(t, "owner@test.com")
		other := seedUser(t, "other@test.com")
		e := seedEvent(t, owner.ID, "Milik Owner")

		body, ctype := multipartBody(t, map[string]string{"name": "Diubah Orang Lain"}, false)
		req := httptest.NewRequest(http.MethodPut, "/api/events/"+itoa(e.ID), body)
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, other.ID))
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)

		expectStatus(t, rec, http.StatusForbidden, "update event milik user lain")

		got := getEventFromDB(t, e.ID)
		if got.Name != "Milik Owner" {
			t.Errorf("event tetap berubah oleh user lain: name=%q", got.Name)
		}
	})
}

// ---------------------------------------------------------------------------
// CRUD: Delete
// ---------------------------------------------------------------------------

func TestDeleteEvent(t *testing.T) {
	t.Run("owner berhasil menghapus beserta gambar di ImageKit", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "deleter@test.com")
		e := seedEvent(t, user.ID, "Akan Dihapus")

		rec := doJSON(env.router, http.MethodDelete, "/api/events/"+itoa(e.ID), tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusOK, "delete event")

		var count int64
		config.DB.Unscoped().Model(&models.Event{}).Where("id = ?", e.ID).Count(&count)
		if count != 0 {
			t.Errorf("event masih ada di DB setelah delete")
		}

		_, deletes := env.ik.snapshot()
		if len(deletes) != 1 || deletes[0] != "old-file-id" {
			t.Errorf("file ImageKit dihapus = %v, want [old-file-id]", deletes)
		}
	})

	t.Run("event tanpa gambar tidak memanggil ImageKit", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "deleter@test.com")
		e := seedEvent(t, user.ID, "Tanpa Gambar")
		config.DB.Model(&e).Updates(map[string]any{"image": "", "image_id": ""})

		rec := doJSON(env.router, http.MethodDelete, "/api/events/"+itoa(e.ID), tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusOK, "delete event tanpa gambar")

		_, deletes := env.ik.snapshot()
		if len(deletes) != 0 {
			t.Errorf("ImageKit delete dipanggil padahal tidak ada gambar: %v", deletes)
		}
	})

	t.Run("gagal hapus file ImageKit: 500 dan event tetap ada", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "deleter@test.com")
		e := seedEvent(t, user.ID, "Gagal Hapus Gambar")
		env.ik.failDelete = true

		rec := doJSON(env.router, http.MethodDelete, "/api/events/"+itoa(e.ID), tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusInternalServerError, "delete imagekit gagal")

		var count int64
		config.DB.Model(&models.Event{}).Where("id = ?", e.ID).Count(&count)
		if count != 1 {
			t.Errorf("event terhapus padahal gagal hapus file ImageKit")
		}
	})

	t.Run("user lain mendapat 403", func(t *testing.T) {
		env := newTestEnv(t)
		owner := seedUser(t, "owner@test.com")
		other := seedUser(t, "other@test.com")
		e := seedEvent(t, owner.ID, "Milik Owner")

		rec := doJSON(env.router, http.MethodDelete, "/api/events/"+itoa(e.ID), tokenFor(t, other.ID), nil)
		expectStatus(t, rec, http.StatusForbidden, "delete event milik orang lain")
	})

	t.Run("tidak ditemukan", func(t *testing.T) {
		env := newTestEnv(t)
		user := seedUser(t, "deleter@test.com")
		rec := doJSON(env.router, http.MethodDelete, "/api/events/999999", tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusNotFound, "delete event tidak ada")
	})
}

// ---------------------------------------------------------------------------
// Auth (dibutuhkan untuk endpoint create/me)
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
			t.Fatalf("decode login: %v (body %q)", err, rec.Body.String())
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
		user := seedUser(t, "me@test.com")

		rec := doJSON(env.router, http.MethodGet, "/api/auth/me", tokenFor(t, user.ID), nil)
		expectStatus(t, rec, http.StatusOK, "get current user")

		resp := decodeJSON(t, rec)
		u := resp["user"].(map[string]any)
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

// ---------------------------------------------------------------------------
// ImageKit client (via fake server)
// ---------------------------------------------------------------------------

func TestImageKitUploadAndDelete(t *testing.T) {
	env := newTestEnv(t)
	client := controllers.InitImageKit()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := client.Files.Upload(ctx, imagekit.FileUploadParams{
		File:     strings.NewReader("fake-png-bytes"),
		FileName: "test.png",
	})
	if err != nil {
		t.Fatalf("upload imagekit: %v", err)
	}
	if res == nil {
		t.Fatal("upload result nil")
	}
	if res.URL != fakeImageURL {
		t.Errorf("upload url = %q, want %q", res.URL, fakeImageURL)
	}
	if res.FileID != fakeFileID {
		t.Errorf("upload fileId = %q, want %q", res.FileID, fakeFileID)
	}

	uploads, _ := env.ik.snapshot()
	if uploads != 1 {
		t.Errorf("fake imagekit menerima %d upload, want 1", uploads)
	}

	if err := client.Files.Delete(ctx, res.FileID); err != nil {
		t.Fatalf("delete imagekit: %v", err)
	}
	_, deletes := env.ik.snapshot()
	if len(deletes) != 1 || deletes[0] != fakeFileID {
		t.Errorf("fake imagekit menerima delete %v, want [%s]", deletes, fakeFileID)
	}
}

// ---------------------------------------------------------------------------
// util
// ---------------------------------------------------------------------------

func itoa(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}
