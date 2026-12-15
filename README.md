# go-backend

REST API event & booking berbasis Gin, **pgx** (PostgreSQL), dan migrasi **goose**.

## Struktur

```
cmd/api/                  entrypoint aplikasi
internal/config/          loader .env (konvensi Laravel) + pgx pool
internal/model/           entitas & DTO response
internal/repository/      seluruh query SQL pgx
internal/handler/         HTTP handler (tipis, inject repository)
internal/middleware/      JWT auth
internal/route/           pendaftaran route
migrations/               file migrasi goose (+ embed.FS untuk test)
tools/tools.go            mengunci dependensi CLI goose
```

## Menjalankan

```bash
cp .env.example .env        # lalu isi nilai aslinya
make migrate-up             # jalankan goose
make run                    # atau: go run ./cmd/api
```

API berjalan di `APP_PORT` (default `8080`).

## Environment (.env)

Mengikuti penamaan Laravel: `APP_NAME`, `APP_ENV`, `APP_DEBUG`, `APP_PORT`,
`APP_URL`, `DB_CONNECTION`, `DB_HOST`, `DB_PORT`, `DB_DATABASE`, `DB_USERNAME`,
`DB_PASSWORD`, `DB_SSLMODE`, `JWT_SECRET`, variabel ImageKit, dan
`TEST_DATABASE_URL`. Nilai environment sistem selalu menang atas `.env`.

## Migrasi

```bash
make migrate-up
make migrate-down
make migrate-status
make migrate-reset
make migrate-create name=tambah_kolom_foo
```

CLI goose dijalankan lewat `go run`, jadi tidak perlu install global. Migrasi
juga kompatibel dengan schema GORM lama (kolom `date_time` dan `deleted_at`
dimigrasikan otomatis tanpa menghapus data).

## Test

```bash
make test
```

Test memakai pgx ke database `TEST_DATABASE_URL` (default `go_db_test`),
membuat database tersebut bila belum ada, menjalankan migrasi goose yang sama,
lalu mengosongkan tabel di awal tiap skenario. ImageKit disimulasikan dengan
`httptest.Server` lokal, jadi tidak butuh kredensial asli.
