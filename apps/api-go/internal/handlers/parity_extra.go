package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

func AdminVerifyUserEmail(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var u models.User
		if err := gdb.Where("id = ?", id).First(&u).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "User not found"})
			return
		}
		supaURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
		serviceKey := strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY"))
		if supaURL != "" && serviceKey != "" {
			body, _ := json.Marshal(map[string]any{"email_confirm": true})
			req, _ := http.NewRequest(http.MethodPut, supaURL+"/auth/v1/admin/users/"+id, bytes.NewReader(body))
			req.Header.Set("apikey", serviceKey)
			req.Header.Set("Authorization", "Bearer "+serviceKey)
			req.Header.Set("Content-Type", "application/json")
			resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
			if err == nil {
				_ = resp.Body.Close()
			}
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "userId": id})
	}
}

func AdminResetUserPassword(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var body struct {
			Password string `json:"password"`
		}
		_ = c.ShouldBindJSON(&body)
		supaURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
		serviceKey := strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY"))
		if supaURL != "" && serviceKey != "" && strings.TrimSpace(body.Password) != "" {
			payload, _ := json.Marshal(map[string]any{"password": body.Password})
			req, _ := http.NewRequest(http.MethodPut, supaURL+"/auth/v1/admin/users/"+id, bytes.NewReader(payload))
			req.Header.Set("apikey", serviceKey)
			req.Header.Set("Authorization", "Bearer "+serviceKey)
			req.Header.Set("Content-Type", "application/json")
			resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
			if err == nil {
				_ = resp.Body.Close()
			}
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "userId": id})
	}
}

func AdminSendTestEmail(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			To      string `json:"to"`
			Subject string `json:"subject"`
		}
		_ = c.ShouldBindJSON(&body)
		to := strings.TrimSpace(body.To)
		if to == "" {
			to = "admin@api-open.local"
		}
		subject := strings.TrimSpace(body.Subject)
		if subject == "" {
			subject = "Api-Open Admin Test Email"
		}
		entry := models.EmailLog{
			ID:        uuid.NewString(),
			To:        to,
			Subject:   subject,
			Category:  "admin_test",
			Status:    "sent",
			CreatedAt: time.Now(),
		}
		_ = gdb.Create(&entry).Error
		c.JSON(http.StatusOK, gin.H{"ok": true, "log": entry})
	}
}

func DuplicateCollection(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var orig models.Collection
		if err := gdb.Preload("Requests", func(db *gorm.DB) *gorm.DB {
			return db.Order(`"order" asc`)
		}).Where("id = ?", id).First(&orig).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Collection not found"})
			return
		}
		newCol := models.Collection{
			ID:          uuid.NewString(),
			WorkspaceID: orig.WorkspaceID,
			Name:        orig.Name + " (Copy)",
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		}
		if err := gdb.Create(&newCol).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		for _, r := range orig.Requests {
			copyReq := models.ApiRequest{
				ID:               uuid.NewString(),
				CollectionID:     newCol.ID,
				Name:             r.Name,
				Method:           r.Method,
				URL:              r.URL,
				Headers:          r.Headers,
				QueryParams:      r.QueryParams,
				PathParams:       r.PathParams,
				Auth:             r.Auth,
				Body:             r.Body,
				Examples:         r.Examples,
				Settings:         r.Settings,
				PreRequestScript: r.PreRequestScript,
				TestScript:       r.TestScript,
				Order:            r.Order,
				CreatedAt:        time.Now(),
				UpdatedAt:        time.Now(),
			}
			_ = gdb.Create(&copyReq).Error
		}
		_ = gdb.Preload("Requests", func(db *gorm.DB) *gorm.DB {
			return db.Order(`"order" asc`)
		}).Where("id = ?", newCol.ID).First(&newCol).Error
		c.JSON(http.StatusCreated, newCol)
	}
}

func GetPublicCollectionDocs(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		colID := c.Param("collectionId")
		var col models.Collection
		if err := gdb.Preload("Requests", func(db *gorm.DB) *gorm.DB {
			return db.Order(`"order" asc`)
		}).Where("id = ?", colID).First(&col).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Collection not found"})
			return
		}
		c.JSON(http.StatusOK, col)
	}
}

func MailAuthLog(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			To       string  `json:"to"`
			Subject  string  `json:"subject"`
			Category string  `json:"category"`
			Status   string  `json:"status"`
			Error    *string `json:"error"`
		}
		_ = c.ShouldBindJSON(&body)
		status := strings.TrimSpace(body.Status)
		if status == "" {
			status = "sent"
		}
		category := strings.TrimSpace(body.Category)
		if category == "" {
			category = "auth"
		}
		entry := models.EmailLog{
			ID:        uuid.NewString(),
			To:        strings.TrimSpace(body.To),
			Subject:   strings.TrimSpace(body.Subject),
			Category:  category,
			Status:    status,
			Error:     body.Error,
			CreatedAt: time.Now(),
		}
		_ = gdb.Create(&entry).Error
		c.JSON(http.StatusCreated, gin.H{"ok": true, "log": entry})
	}
}

func UpdateMonitor(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		updates := map[string]any{"updatedAt": time.Now()}
		for _, k := range []string{"name", "intervalMinutes", "enabled"} {
			if v, ok := body[k]; ok {
				updates[k] = v
			}
		}
		if err := gdb.Model(&models.Monitor{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		var mon models.Monitor
		_ = gdb.Where("id = ?", id).First(&mon).Error
		c.JSON(http.StatusOK, mon)
	}
}

func ProxyGrpc() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, _ := io.ReadAll(c.Request.Body)
		c.JSON(http.StatusBadRequest, gin.H{
			"ok":      false,
			"message": "Native gRPC proxy requires Desktop runtime or NestJS gRPC-js adapter",
			"payload": string(raw),
		})
	}
}

func ProxyGrpcReflect() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusBadRequest, gin.H{
			"ok":      false,
			"message": "gRPC reflection requires Desktop runtime or NestJS gRPC-js adapter",
		})
	}
}

func ProxyDbQuery() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusBadRequest, gin.H{
			"ok":      false,
			"message": "Local DB SQL Client is only available in Api-Open Desktop",
		})
	}
}
