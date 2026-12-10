package controllers

import (
	"errors"
	"go-backend/config"
	"go-backend/models"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthRegisterInput struct {
	Name string `json:"name" binding:"required"`
	Email string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
}

type AuthLoginInput struct {
	Email string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
}

func RegisterInput(context *gin.Context) {
	var input AuthRegisterInput

	//validation
	err:= context.ShouldBindJSON(&input)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{
			"error" : "Bad request",
		})
		return
	}

	//hashing
	hashedPw, hashErr := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if hashErr != nil {
		context.JSON(http.StatusBadRequest, gin.H{
			"error" : "Unencrypted password",
		})
		return
	}

	// save data / input data
	user:= models.User{
		Name: input.Name,
		Email: input.Email,
		Password: string(hashedPw),
	}

	createdUser := config.DB.Create(&user).Error

	if createdUser != nil {
		context.JSON(http.StatusBadRequest, gin.H{
			"error" : "Failed to input",
		})
		return
	}

	context.JSON(http.StatusCreated, gin.H{
		"message" : "Data Created Successfully",
		"user" : gin.H{
			"id" : user.ID,
			"name" : user.Name,
			"email" : user.Email,
			"events" : user.Event,
		},
	})
}

func LoginInput(context *gin.Context) {
	var input AuthLoginInput
	err := context.ShouldBindJSON(&input)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{
			"Error" : "Bad request",
		})
	return
	}

	var user models.User
	hasUser := config.DB.Where("email = ?", input.Email).First(&user).Error
	if hasUser != nil {
		context.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized/Unregistered Email",
		})
		return
	}

	errMatchPw := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(input.Password))
	if errMatchPw != nil {
		context.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized/Unregistered Password",
		})
		return
	}



	//Create user token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub" : user.ID,
		"exp" : time.Now().Add(time.Hour * 24 * 7).Unix(),
	})

	tokenString, err := token.SignedString([]byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to create toke",
		})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"message" : "Login Successful",
		"token": tokenString,
		"user" : gin.H{
			"id" : user.ID,
			"name" : user.Name,
			"email" : user.Email,
			"events" : user.Event,
		}, 
	})
}

//Checking user auth and token
func GetCurrentUser(context *gin.Context) {
	userId, exists := context.Get("userID")
	if !exists{
		context.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Can't Authenticate",
		})
		return
	}

	var user models.User
	userData := config.DB.Select("id", "name", "email").First(&user, userId)
	if userData.Error != nil {
		if errors.Is(userData.Error, gorm.ErrRecordNotFound) {
			context.JSON(http.StatusNotFound, gin.H{
				"error" : "User Not found",
			})
		} else {
			context.JSON(http.StatusInternalServerError, gin.H{
				"error" : userData.Error.Error(),
			})
		}
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"user" : gin.H{
			"id" : user.ID,
			"name" : user.Name,
			"email" : user.Email,
			"event" : user.Event,
		},
	})
}