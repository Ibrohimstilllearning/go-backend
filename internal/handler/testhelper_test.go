package handler_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"

	"go-backend/internal/config"
	"go-backend/internal/handler"
	"go-backend/internal/model"
	"go-backend/internal/repository"
	"go-backend/internal/route"
	"go-backend/migrations"
)

const (
	testJWTSecret = "test-secret"
	fakeImageURL  = "https://ik.test/fake-image.png"
	fakeFileID    = "fake-file-id"
	testDBName    = "go_db_test"
)

// ---------------------------------------------------------------------------
// Fake ImageKit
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
// Test environment (pgx + Postgres)
// ---------------------------------------------------------------------------

type testEnv struct {
	router   *gin.Engine
	ik       *fakeImageKit
	pool     *pgxpool.Pool
	users    *repository.UserRepository
	events   *repository.EventRepository
	bookings *repository.BookingRepository
}

var migrateOnce sync.Once

func testDSN(t *testing.T) string {
	t.Helper()
	_ = godotenv.Load()
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		return dsn
	}
	return fmt.Sprintf("postgres://postgres@127.0.0.1:5432/%s?sslmode=disable", testDBName)
}

func ensureTestDatabase(t *testing.T, dsn string) {
	t.Helper()

	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse DSN pengujian: %v", err)
	}
	admin := cfg.Copy()
	admin.Database = "postgres"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := pgx.ConnectConfig(ctx, admin)
	if err != nil {
		t.Fatalf("koneksi ke database admin: %v", err)
	}
	defer conn.Close(ctx)

	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)", cfg.Database).Scan(&exists); err != nil {
		t.Fatalf("cek database pengujian: %v", err)
	}
	if !exists {
		name := pgx.Identifier{cfg.Database}.Sanitize()
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
			t.Fatalf("buat database pengujian: %v", err)
		}
	}
}

func migrateTestDatabase(t *testing.T, dsn string) {
	t.Helper()

	migrateOnce.Do(func() {
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatalf("buka sql.DB untuk goose: %v", err)
		}
		defer db.Close()

		goose.SetBaseFS(migrations.FS)
		if err := goose.SetDialect("postgres"); err != nil {
			t.Fatalf("set dialect goose: %v", err)
		}
		if err := goose.Up(db, "."); err != nil {
			t.Fatalf("jalankan migrasi goose: %v", err)
		}
	})
}

func databaseConfigFromDSN(t *testing.T, dsn string) config.DatabaseConfig {
	t.Helper()

	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse DSN pengujian: %v", err)
	}
	return config.DatabaseConfig{
		Connection: "postgres",
		Host:       cfg.Host,
		Port:       strconv.Itoa(int(cfg.Port)),
		Database:   cfg.Database,
		Username:   cfg.User,
		Password:   cfg.Password,
		SSLMode:    "disable",
	}
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)
	dsn := testDSN(t)
	ensureTestDatabase(t, dsn)
	migrateTestDatabase(t, dsn)

	ik := newFakeImageKit(t)
	t.Setenv("IMAGE_KIT_BASE_URL", ik.server.URL)
	t.Setenv("IMAGEKIT_PRIVATE_KEY", "test-private-key")
	t.Setenv("JWT_SECRET", testJWTSecret)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.Database = databaseConfigFromDSN(t, dsn)

	pool, err := config.NewPool(context.Background(), cfg.Database)
	if err != nil {
		t.Fatalf("buat pool pengujian: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(context.Background(),
		`TRUNCATE TABLE bookings, events, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("bersihkan tabel pengujian: %v", err)
	}

	deps := handler.Deps{
		Config:   cfg,
		Users:    repository.NewUserRepository(pool),
		Events:   repository.NewEventRepository(pool),
		Bookings: repository.NewBookingRepository(pool),
	}

	return &testEnv{
		router: route.New(deps), ik: ik, pool: pool,
		users: deps.Users, events: deps.Events, bookings: deps.Bookings,
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func seedUser(t *testing.T, env *testEnv, email string) model.User {
	t.Helper()
	u := &model.User{Name: strings.Split(email, "@")[0], Email: email, Password: "x"}
	if err := env.users.Create(context.Background(), u); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return *u
}

func seedEvent(t *testing.T, env *testEnv, userID int64, name string) model.Event {
	t.Helper()
	e := &model.Event{
		Name: name, Description: "seed description", Location: "seed location",
		DateTime: time.Now().UTC().Truncate(time.Second),
		Image: "https://old.test/old.png", ImageID: "old-file-id", UserID: userID,
	}
	if err := env.events.Create(context.Background(), e); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	return *e
}

func seedBooking(t *testing.T, env *testEnv, userID, eventID int64, code string) model.Booking {
	t.Helper()
	b := &model.Booking{
		BookingCode: code, PhoneNumber: "081234567890", UserID: userID, EventID: eventID,
	}
	if err := env.bookings.Create(context.Background(), b); err != nil {
		t.Fatalf("seed booking: %v", err)
	}
	return *b
}

func tokenFor(t *testing.T, userID int64) string {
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

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, label string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: status = %d, want %d, body = %q", label, rec.Code, want, rec.Body.String())
	}
}

func countRows(t *testing.T, env *testEnv, table string) int64 {
	t.Helper()
	var count int64
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s", pgx.Identifier{table}.Sanitize())
	if err := env.pool.QueryRow(context.Background(), query).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}
