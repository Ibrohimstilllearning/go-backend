//go:build tools

// Package tools hanya dipakai untuk mengunci dependensi CLI goose supaya
// `go run github.com/pressly/goose/v3/cmd/goose` tetap bisa dipakai setelah
// `go mod tidy`, tanpa perlu install global.
package tools

import _ "github.com/pressly/goose/v3/cmd/goose"
