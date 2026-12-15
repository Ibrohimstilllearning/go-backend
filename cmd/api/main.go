package main

import (
	"context"
	"log"

	"github.com/gin-gonic/gin"

	"go-backend/internal/config"
	"go-backend/internal/handler"
	"go-backend/internal/repository"
	"go-backend/internal/route"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Konfigurasi tidak valid: ", err)
	}

	if cfg.App.Debug {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	ctx := context.Background()
	pool, err := config.NewPool(ctx, cfg.Database)
	if err != nil {
		log.Fatal("Database Connection failed: ", err)
	}
	defer pool.Close()

	deps := handler.Deps{
		Config:   cfg,
		Users:    repository.NewUserRepository(pool),
		Events:   repository.NewEventRepository(pool),
		Bookings: repository.NewBookingRepository(pool),
	}

	server := route.New(deps)
	log.Printf("%s siap di port %s (env: %s)", cfg.App.Name, cfg.App.Port, cfg.App.Env)
	if err := server.Run(":" + cfg.App.Port); err != nil {
		log.Fatal("Server failed to start: ", err)
	}
}
