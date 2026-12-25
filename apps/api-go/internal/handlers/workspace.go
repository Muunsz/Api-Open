package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

func ListWorkspaces(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if gdb == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"message": "Database not connected"})
			return
		}
		user, hasUser := middleware.GetAuthUser(c)
		var list []models.Workspace
		if hasUser {
			err := gdb.Joins(`JOIN "WorkspaceMember" wm ON wm."workspaceId" = "Workspace".id`).
				Where(`wm."userId" = ?`, user.ID).
				Preload("Members.User").
				Order(`"Workspace"."createdAt" asc`).
				Find(&list).Error
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
				return
			}
			c.JSON(http.StatusOK, list)
			return
		}
		if err := gdb.Order(`"createdAt" desc`).Limit(100).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateWorkspace(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		var body struct {
			Name    string  `json:"name" binding:"required"`
			Type    string  `json:"type"`
			Summary *string `json:"summary"`
			Readme  *string `json:"readme"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		wsType := strings.ToUpper(strings.TrimSpace(body.Type))
		if wsType != "TEAM" {
			wsType = "PERSONAL"
		}
		ws := models.Workspace{
			ID:        uuid.NewString(),
			Name:      strings.TrimSpace(body.Name),
			Summary:   body.Summary,
			Readme:    body.Readme,
			Type:      wsType,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		err := gdb.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&ws).Error; err != nil {
				return err
			}
			return tx.Create(&models.WorkspaceMember{
				ID:          uuid.NewString(),
				WorkspaceID: ws.ID,
				UserID:      user.ID,
				Role:        "OWNER",
				CreatedAt:   time.Now(),
			}).Error
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, ws)
	}
}

func UpdateWorkspace(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("workspaceId")
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		updates := map[string]any{"updatedAt": time.Now()}
		for _, k := range []string{"name", "summary", "readme"} {
			if v, exists := body[k]; exists {
				updates[k] = v
			}
		}
		if err := gdb.Model(&models.Workspace{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		var ws models.Workspace
		_ = gdb.Where("id = ?", id).First(&ws).Error
		c.JSON(http.StatusOK, ws)
	}
}

func DeleteWorkspace(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("workspaceId")
		if err := gdb.Delete(&models.Workspace{}, "id = ?", id).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func GetProfileMe(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		var dbUser models.User
		if err := gdb.Where("id = ?", u.ID).First(&dbUser).Error; err != nil {
			c.JSON(http.StatusOK, gin.H{"id": u.ID, "email": u.Email})
			return
		}
		c.JSON(http.StatusOK, dbUser)
	}
}

func UpdateProfileMe(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		var body struct {
			Name      *string `json:"name"`
			AvatarURL *string `json:"avatarUrl"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		updates := map[string]any{"updatedAt": time.Now()}
		if body.Name != nil {
			updates["name"] = *body.Name
		}
		if body.AvatarURL != nil {
			updates["avatarUrl"] = *body.AvatarURL
		}
		_ = gdb.Model(&models.User{}).Where("id = ?", u.ID).Updates(updates).Error
		var dbUser models.User
		_ = gdb.Where("id = ?", u.ID).First(&dbUser).Error
		c.JSON(http.StatusOK, dbUser)
	}
}

func ListActivityLogs(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		var logs []models.ActivityLog
		if err := gdb.Where("user_id = ?", u.ID).Order("created_at desc").Limit(100).Find(&logs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, logs)
	}
}

func CreateActivityLog(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		var body struct {
			WorkspaceID *string `json:"workspaceId"`
			Type        string  `json:"type"`
			Method      *string `json:"method"`
			URL         *string `json:"url"`
			StatusCode  *int    `json:"statusCode"`
			DurationMs  *int    `json:"durationMs"`
			Message     string  `json:"message"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		entry := models.ActivityLog{
			ID:          uuid.NewString(),
			UserID:      u.ID,
			WorkspaceID: body.WorkspaceID,
			Type:        body.Type,
			Method:      body.Method,
			URL:         body.URL,
			StatusCode:  body.StatusCode,
			DurationMs:  body.DurationMs,
			Message:     body.Message,
			CreatedAt:   time.Now(),
		}
		if err := gdb.Create(&entry).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, entry)
	}
}

func ClearActivityLogs(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		_ = gdb.Delete(&models.ActivityLog{}, "user_id = ?", u.ID).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
