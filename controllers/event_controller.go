package controllers

import (
	"context"
	"errors"
	"go-backend/config"
	"go-backend/models"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/imagekit-developer/imagekit-go/v2"
	"github.com/imagekit-developer/imagekit-go/v2/option"
	"gorm.io/gorm"
)

func InitImageKit() *imagekit.Client{
	client := imagekit.NewClient(
		option.WithPrivateKey(os.Getenv("IMAGEKIT_PRIVATE_KEY")),
	)
	return &client
}

func CreateEvent(c *gin.Context) {
	//ambil user dari token yang sudah divalidasi middleware
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}

	//parse datetime lebih dulu supaya tidak upload file kalau formatnya salah
	dateTimeStr := c.PostForm("datetime")
	if dateTimeStr == "" {
		//terima juga nama field lama supaya klien existing tidak rusak
		dateTimeStr = c.PostForm("dateTimeStr")
	}
	parsedTime, errParse := time.Parse(time.RFC3339, dateTimeStr)
	if errParse != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error" : "Invalid datetime format, use RFC3339",
		})
		return
	}

	//menerima file form id
	file, header, err := c.Request.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error" : "Upload image!",
		})
		return
	}
	defer file.Close()
	fileName := header.Filename
	ik := InitImageKit()
	uploadRes, errUpload := ik.Files.Upload(context.Background(), imagekit.FileUploadParams{
		File: file,
		FileName: fileName,
	})

	if errUpload != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error" : "ImageKit upload failed",
		})
		return
	}

	//save into db
	event := models.Event{
		Name: c.PostForm("name"),
		Description: c.PostForm("description"),
		Location: c.PostForm("location"),
		DateTime: parsedTime,
		Image: uploadRes.URL,
		ImageID: uploadRes.FileID,
		UserId: userID.(int),
	}

	//export the result to db
	if errCreate := config.DB.Create(&event).Error; errCreate != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to save event",
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message" : "Successfully Created",
		"event" : event,
	})

}

func GetEvent(context *gin.Context) {
	var events []models.Event

	//query dasar, filter menumpuk di sini
	query := config.DB.Model(&models.Event{})

	//filter berdasarkan name/description (case-insensitive)
	if search := strings.TrimSpace(context.Query("search")); search != "" {
		keyword := escapeLike(search)
		condition := "LOWER(name) LIKE ? ESCAPE '\\' OR LOWER(description) LIKE ? ESCAPE '\\'"
		if config.DB.Dialector.Name() == "postgres" {
			//PostgreSQL: ILIKE, bisa pakai index trigram
			condition = "name ILIKE ? ESCAPE '\\' OR description ILIKE ? ESCAPE '\\'"
		} else {
			//driver lain (SQLite dipakai test): LIKE case-insensitive butuh LOWER()
			keyword = strings.ToLower(keyword)
		}
		query = query.Where(condition, keyword, keyword)
	}

	//hitung total sebelum limit; Session supaya Count tidak mengotori statement Find
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to count events",
		})
		return
	}

	//tangkap page & limit beserta nilai default/validasinya
	page, errPage := strconv.Atoi(context.DefaultQuery("page", "1"))
	if errPage != nil || page < 1 {
		page = 1
	}
	limit, errLimit := strconv.Atoi(context.DefaultQuery("limit", "10"))
	if errLimit != nil || limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	offset := (page - 1) * limit
	totalPage := 0
	if total > 0 {
		totalPage = int(math.Ceil(float64(total) / float64(limit)))
	}

	//hanya ambil kolom user yang aman, jangan pernah tarik password
	err := query.
		Preload("User", selectUserSafe).
		Limit(limit).
		Offset(offset).
		Find(&events).Error
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to load events",
		})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"message" : "Data Shown!",
		"event" : events,
		"meta" : gin.H{
			"page" : page,
			"limit" : limit,
			"total" : total,
			"total_page" : totalPage,
		},
	})

}

func GetEventByUser(context *gin.Context) {
	userID, exists := context.Get("userID")
	if !exists {
		context.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}

	var events []models.Event
	err := config.DB.
		Preload("User", selectUserSafe).
		Where("user_id = ?", userID).
		Find(&events).Error
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to load events",
		})
		return
	}

	if len(events) == 0 {
		context.JSON(http.StatusNotFound, gin.H{
			"error" : "Event not found",
		})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"message" : "Data Shown!",
		"event" : events,
	})
}

//selectUserSafe batasi kolom user yang boleh ikut response (tanpa password)
func selectUserSafe(db *gorm.DB) *gorm.DB {
	return db.Select("id", "name", "email")
}

//escapeLike menetralkan wildcard LIKE dari input user (% dan _)
func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(s) + "%"
}

func GetEventById(context *gin.Context) {
	var event models.Event

	paramsId := context.Param("id")

	eventData := config.DB.
		Preload("User", selectUserSafe).
		Preload("Booking").
		Preload("Booking.User", selectUserSafe).
		First(&event, paramsId)

	// Perbaikan: config.DB.First() mengembalikan *gorm.DB yang tidak pernah nil.
	// Yang harus dicek adalah field .Error, lalu bedakan antara record tidak ditemukan (404)
	// dan error database lainnya (500).
	if eventData.Error != nil {
		if errors.Is(eventData.Error, gorm.ErrRecordNotFound) {
			context.JSON(http.StatusNotFound, gin.H{
				"error": "Data Not Found",
			})
			return
		}

		context.JSON(http.StatusInternalServerError, gin.H{
			"error": eventData.Error.Error(),
		})
		return
	}

	//use find to show
	//config.DB.Find(&event)

	context.JSON(http.StatusOK, gin.H{
		"message" : "Data Shown!",
		"event" : event,
	})


}

func UpdateEvent(c *gin.Context) {
	var event models.Event

	//hanya pemilik event yang boleh mengubah
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}

	paramId := c.Param("id")
	eventData := config.DB.First(&event, paramId)

	if eventData.Error != nil {
		if errors.Is(eventData.Error, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"Error" : "Data Not Found",
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"Error" : eventData.Error.Error(),
			})
		}
		return
	}

	if event.UserId != userID.(int) {
		c.JSON(http.StatusForbidden, gin.H{
			"error" : "forbidden",
		})
		return
	}

	file, header, err := c.Request.FormFile("image")
	if err == nil {
		defer file.Close()

		ik := InitImageKit()

		fileName := header.Filename
		uploadRes, errUpload := ik.Files.Upload(context.Background(), imagekit.FileUploadParams{
			File: file,
			FileName: fileName,
		})

		if errUpload != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error" : "ImageKit upload failed",
			})
			return
		}

		if event.ImageID != "" {
			ik.Files.Delete(context.Background(), event.ImageID)
		}
		event.Image = uploadRes.URL
		event.ImageID = uploadRes.FileID
	}

	if name := c.PostForm("name"); name != "" {
		event.Name = name
	}
	if description := c.PostForm("description"); description != "" {
		event.Description = description
	}
	if location := c.PostForm("location"); location != "" {
		event.Location = location
	}
	dateTimeStr := c.PostForm("datetime")
	if dateTimeStr == "" {
		//kompatibel dengan nama field yang dipakai sebelumnya
		dateTimeStr = c.PostForm("dateTimeStr")
	}
	if dateTimeStr != "" {
		parseTime, errParse := time.Parse(time.RFC3339, dateTimeStr)
		if errParse != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error" : "Invalid datetime format, use RFC3339",
			})
			return
		}
		event.DateTime = parseTime
	}

	if errSave := config.DB.Save(&event).Error; errSave != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to update event",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message" : "Successfully update",
		"event" : event,
	})
}

func DeleteEvent(c *gin.Context) {
	var event models.Event

	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error" : "Unauthorized",
		})
		return
	}

	paramsId := c.Param("id")

	eventData := config.DB.First(&event, paramsId)
	if eventData.Error != nil {
		if errors.Is(eventData.Error, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"error" : "Data Not Found",
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error" : eventData.Error.Error(),
			})
		}
		return
	}

	if event.UserId != userID.(int) {
		c.JSON(http.StatusForbidden, gin.H{
			"error" : "forbidden",
		})
		return
	}

	//hapus file gambar di ImageKit supaya storage tidak menumpuk
	if event.ImageID != "" {
		ik := InitImageKit()
		if errDelete := ik.Files.Delete(context.Background(), event.ImageID); errDelete != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error" : "ImageKit delete failed",
			})
			return
		}
	}

	if errDelete := config.DB.Unscoped().Delete(&event).Error; errDelete != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error" : "Failed to delete event",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message" : "Deleted",
	})
}