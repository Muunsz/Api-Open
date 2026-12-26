package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

var apiKeyMigrateOnce sync.Once

func ensureApiKeyTable(gdb *gorm.DB) {
	if gdb == nil {
		return
	}
	apiKeyMigrateOnce.Do(func() {
		_ = gdb.AutoMigrate(&models.WorkspaceApiKey{})
	})
}

func ListWorkspaceApiKeys(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ensureApiKeyTable(gdb)
		wsID := c.Param("workspaceId")
		var keys []models.WorkspaceApiKey
		if err := gdb.Where(`"workspaceId" = ?`, wsID).Order(`"createdAt" desc`).Find(&keys).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, keys)
	}
}

func CreateWorkspaceApiKey(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ensureApiKeyTable(gdb)
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		wsID := c.Param("workspaceId")
		var body struct {
			Name string `json:"name" binding:"required"`
			Role string `json:"role"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		role := strings.ToUpper(strings.TrimSpace(body.Role))
		if role != "ADMIN" && role != "EDITOR" && role != "VIEWER" {
			role = "EDITOR"
		}

		randBytes := make([]byte, 24)
		_, _ = rand.Read(randBytes)
		rawSecret := "ao_live_" + hex.EncodeToString(randBytes)
		sum := sha256.Sum256([]byte(rawSecret))
		hash := hex.EncodeToString(sum[:])

		rec := models.WorkspaceApiKey{
			ID:          uuid.NewString(),
			WorkspaceID: wsID,
			Name:        strings.TrimSpace(body.Name),
			KeyPrefix:   rawSecret[:16] + "...",
			KeyHash:     hash,
			Role:        role,
			CreatedBy:   u.ID,
			CreatedAt:   time.Now().UTC(),
		}
		if err := gdb.Create(&rec).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{
			"apiKey": rec,
			"token":  rawSecret,
		})
	}
}

func DeleteWorkspaceApiKey(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ensureApiKeyTable(gdb)
		id := c.Param("id")
		if err := gdb.Where("id = ?", id).Delete(&models.WorkspaceApiKey{}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
