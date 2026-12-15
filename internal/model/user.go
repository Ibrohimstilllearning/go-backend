package model

import "time"

// User adalah entitas tabel users. Password sengaja tidak pernah dikirim ke
// response karena tag json:"-".
type User struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Password  string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
