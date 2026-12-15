// Package migrations menyimpan file migrasi goose sekaligus mengeksposnya
// lewat embed.FS supaya test bisa menjalankan migrasi yang sama dengan CLI.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
