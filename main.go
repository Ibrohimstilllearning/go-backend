package main

import (
	"go-backend/config"
	"go-backend/controllers"
	"go-backend/middleware"
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal(".env not found")
	}

	// default ke release mode; set GIN_MODE=debug kalau butuh log debug
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	config.ConnectDB()
	server := gin.Default()
	//jangan percaya header proxy apa pun secara default
	if err := server.SetTrustedProxies(nil); err != nil {
		log.Fatal("Failed to set trusted proxies: ", err)
	}

	//Route Grouping
	api := server.Group("/api") 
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

	if err := server.Run(":8080"); err != nil {
		log.Fatal("Server failed to start: ", err)
	}
}



