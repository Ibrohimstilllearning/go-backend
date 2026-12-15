package handler

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/imagekit-developer/imagekit-go/v2"

	"go-backend/internal/model"
	"go-backend/internal/repository"
)

func (d Deps) CreateEvent(c *gin.Context) {
	userID, ok := userIDFrom(c)
	if !ok {
		unauthorized(c)
		return
	}

	dateTimeStr := c.PostForm("datetime")
	if dateTimeStr == "" {
		// Kompatibel dengan klien lama yang memakai nama field dateTimeStr.
		dateTimeStr = c.PostForm("dateTimeStr")
	}
	parsedTime, err := time.Parse(time.RFC3339, dateTimeStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid datetime format, use RFC3339"})
		return
	}

	file, header, err := c.Request.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Upload image!"})
		return
	}
	defer file.Close()

	upload, err := d.imageKit().Files.Upload(context.Background(), imagekit.FileUploadParams{
		File: file, FileName: header.Filename,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ImageKit upload failed"})
		return
	}

	event := &model.Event{
		Name:        c.PostForm("name"),
		Description: c.PostForm("description"),
		Location:    c.PostForm("location"),
		DateTime:    parsedTime,
		Image:       upload.URL,
		ImageID:     upload.FileID,
		UserID:      userID,
	}
	if err := d.Events.Create(c.Request.Context(), event); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save event"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Successfully Created", "event": event})
}

func (d Deps) GetEvent(c *gin.Context) {
	search := c.Query("search")

	total, err := d.Events.Count(c.Request.Context(), search)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to count events"})
		return
	}

	page, errPage := strconv.Atoi(c.DefaultQuery("page", "1"))
	if errPage != nil || page < 1 {
		page = 1
	}
	limit, errLimit := strconv.Atoi(c.DefaultQuery("limit", "10"))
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

	events, err := d.Events.List(c.Request.Context(), repository.EventFilter{
		Search: search, Limit: limit, Offset: offset,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load events"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Data Shown!",
		"event":   events,
		"meta": gin.H{
			"page":       page,
			"limit":      limit,
			"total":      total,
			"total_page": totalPage,
		},
	})
}

func (d Deps) GetEventByUser(c *gin.Context) {
	userID, ok := userIDFrom(c)
	if !ok {
		unauthorized(c)
		return
	}

	events, err := d.Events.ListByUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load events"})
		return
	}
	if len(events) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Event not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Data Shown!", "event": events})
}

func (d Deps) GetEventByID(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data Not Found"})
		return
	}

	event, err := d.Events.FindView(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data Not Found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	bookings, err := d.Bookings.ListByEvent(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load bookings"})
		return
	}
	event.Bookings = bookings

	c.JSON(http.StatusOK, gin.H{"message": "Data Shown!", "event": event})
}

func (d Deps) UpdateEvent(c *gin.Context) {
	userID, ok := userIDFrom(c)
	if !ok {
		unauthorized(c)
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data Not Found"})
		return
	}

	event, err := d.Events.FindByID(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data Not Found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if event.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	file, header, err := c.Request.FormFile("image")
	if err == nil {
		defer file.Close()
		upload, errUpload := d.imageKit().Files.Upload(context.Background(), imagekit.FileUploadParams{
			File: file, FileName: header.Filename,
		})
		if errUpload != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "ImageKit upload failed"})
			return
		}

		// Gambar lama hanya dihapus setelah upload baru berhasil.
		if event.ImageID != "" {
			_ = d.imageKit().Files.Delete(context.Background(), event.ImageID)
		}
		event.Image = upload.URL
		event.ImageID = upload.FileID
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
		dateTimeStr = c.PostForm("dateTimeStr")
	}
	if dateTimeStr != "" {
		parsedTime, errParse := time.Parse(time.RFC3339, dateTimeStr)
		if errParse != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid datetime format, use RFC3339"})
			return
		}
		event.DateTime = parsedTime
	}

	if err := d.Events.Update(c.Request.Context(), event); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update event"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Successfully update", "event": event})
}

func (d Deps) DeleteEvent(c *gin.Context) {
	userID, ok := userIDFrom(c)
	if !ok {
		unauthorized(c)
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data Not Found"})
		return
	}

	event, err := d.Events.FindByID(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data Not Found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if event.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	if event.ImageID != "" {
		if err := d.imageKit().Files.Delete(context.Background(), event.ImageID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "ImageKit delete failed"})
			return
		}
	}

	if err := d.Events.Delete(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete event"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}
