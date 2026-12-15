package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config menampung semua konfigurasi aplikasi. Pola penamaannya mengikuti
// konvensi Laravel: variabel dibaca dari .env (atau environment sistem).
type Config struct {
	App      AppConfig
	Database DatabaseConfig
	JWT      JWTConfig
	ImageKit ImageKitConfig
}

type AppConfig struct {
	Name  string
	Env   string
	Debug bool
	Port  string
	URL   string
}

type DatabaseConfig struct {
	Connection string
	Host       string
	Port       string
	Database   string
	Username   string
	Password   string
	SSLMode    string
}

// DSN menghasilkan connection string keyword/value untuk pgxpool.
func (d DatabaseConfig) DSN() string {
	parts := []string{
		"host=" + d.Host,
		"port=" + d.Port,
		"dbname=" + d.Database,
		"user=" + d.Username,
		"sslmode=" + d.SSLMode,
	}
	if d.Password != "" {
		parts = append(parts, "password="+d.Password)
	}
	return strings.Join(parts, " ")
}

// URL menghasilkan connection string bentuk URI (dipakai goose CLI & psql).
func (d DatabaseConfig) URL() string {
	user := d.Username
	if d.Password != "" {
		user += ":" + d.Password
	}
	return fmt.Sprintf("postgres://%s@%s:%s/%s?sslmode=%s",
		user, d.Host, d.Port, d.Database, d.SSLMode)
}

type JWTConfig struct {
	Secret string
}

type ImageKitConfig struct {
	PublicKey  string
	PrivateKey string
	URL        string
}

// Load membaca .env lalu environment sistem. Environment sistem menang atas
// nilai di .env, sehingga aman dipakai di container / CI.
func Load() (*Config, error) {
	// .env opsional: di produksi nilai bisa disuplai langsung lewat environment.
	_ = godotenv.Load()

	cfg := &Config{
		App: AppConfig{
			Name:  env("APP_NAME", "Go Backend"),
			Env:   env("APP_ENV", "local"),
			Debug: boolEnv("APP_DEBUG", true),
			Port:  env("APP_PORT", "8080"),
			URL:   env("APP_URL", "http://localhost:8080"),
		},
		Database: DatabaseConfig{
			Connection: env("DB_CONNECTION", "postgres"),
			Host:       env("DB_HOST", "127.0.0.1"),
			Port:       env("DB_PORT", "5432"),
			Database:   env("DB_DATABASE", "go_db"),
			Username:   env("DB_USERNAME", "postgres"),
			Password:   env("DB_PASSWORD", ""),
			SSLMode:    env("DB_SSLMODE", "disable"),
		},
		JWT: JWTConfig{
			Secret: os.Getenv("JWT_SECRET"),
		},
		ImageKit: ImageKitConfig{
			PublicKey:  os.Getenv("IMAGEKIT_PUBLIC_KEY"),
			PrivateKey: os.Getenv("IMAGEKIT_PRIVATE_KEY"),
			URL:        os.Getenv("IMAGEKIT_URL_ENDPOINT"),
		},
	}

	if cfg.Database.Connection != "postgres" {
		return nil, fmt.Errorf("DB_CONNECTION %q tidak didukung", cfg.Database.Connection)
	}
	if cfg.JWT.Secret == "" {
		return nil, fmt.Errorf("JWT_SECRET wajib diisi")
	}

	return cfg, nil
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func boolEnv(key string, fallback bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok || raw == "" {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}
