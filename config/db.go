package config

import (
	"go-backend/models"
	"log"
	"os"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var DB *gorm.DB

func ConnectDB() {
	//connecting the env
	dsn := os.Getenv("DATABASE_URI")

	if dsn == "" {
		log.Fatal("Unsigned env")
	}
	//opening the db
	database, err:= gorm.Open(postgres.Open(dsn), &gorm.Config{})

	if err != nil {
		log.Fatal("Database Connection failed: ", err)
	}

	err = database.AutoMigrate(&models.Event{}, &models.User{}, &models.Booking{})
	if err != nil {
		log.Fatal("failed to migrate: ", err)
	}

	DB= database
	log.Println("Database Connection Successful")
}