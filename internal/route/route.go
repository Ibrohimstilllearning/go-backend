package route

import (
	"github.com/gin-gonic/gin"

	"go-backend/internal/handler"
	"go-backend/internal/middleware"
)

// New menyusun router beserta dependency injection untuk seluruh handler.
func New(deps handler.Deps) *gin.Engine {
	server := gin.Default()

	// Jangan percaya header proxy apa pun secara default.
	_ = server.SetTrustedProxies(nil)

	auth := middleware.RequiredAuth(deps.Config.JWT.Secret)

	api := server.Group("/api")
	{
		api.GET("/events", deps.GetEvent)
		api.GET("/events/:id", deps.GetEventByID)

		api.POST("/auth/register", deps.Register)
		api.POST("/auth/login", deps.Login)

		protected := api.Group("/")
		protected.Use(auth)
		{
			protected.GET("/auth/me", deps.GetCurrentUser)
			protected.GET("/events/user", deps.GetEventByUser)
			protected.POST("/events", deps.CreateEvent)
			protected.PUT("/events/:id", deps.UpdateEvent)
			protected.DELETE("/events/:id", deps.DeleteEvent)

			protected.POST("/booking", deps.CreateBooking)
			protected.GET("/booking", deps.GetBookingByUser)
			protected.DELETE("/booking/:id", deps.DeleteBooking)
		}
	}

	return server
}
