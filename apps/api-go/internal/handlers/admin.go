package handlers

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

func AdminLogin() gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Username   string `json:"username"`
			Email      string `json:"email"`
			Identifier string `json:"identifier"`
			Password   string `json:"password" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		expectedUser := os.Getenv("ADMIN_USERNAME")
		if expectedUser == "" {
			expectedUser = os.Getenv("ADMIN_EMAIL")
		}
		if expectedUser == "" {
			expectedUser = "admin"
		}
		expectedPass := os.Getenv("ADMIN_PASSWORD")
		if expectedPass == "" {
			expectedPass = "admin123"
		}
		suppliedUser := strings.TrimSpace(body.Username)
		if suppliedUser == "" {
			suppliedUser = strings.TrimSpace(body.Email)
		}
		if suppliedUser == "" {
			suppliedUser = strings.TrimSpace(body.Identifier)
		}
		if suppliedUser != "" && suppliedUser != expectedUser {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Invalid admin credentials"})
			return
		}
		if body.Password != expectedPass {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Invalid admin credentials"})
			return
		}
		token := middleware.SignAdminToken(expectedUser, 24*time.Hour)
		c.JSON(http.StatusOK, gin.H{
			"token":    token,
			"username": expectedUser,
			"admin": gin.H{
				"email": expectedUser,
				"sub":   expectedUser,
			},
		})
	}
}

func AdminMe() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, _ := c.Get("adminUser")
		c.JSON(http.StatusOK, gin.H{
			"authenticated": true,
			"username":      user,
			"admin": gin.H{
				"sub":   user,
				"email": user,
			},
		})
	}
}

func AdminOverview(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var users, workspaces, collections, requests, environments, histories, snapshots int64
		gdb.Model(&models.User{}).Count(&users)
		gdb.Model(&models.Workspace{}).Count(&workspaces)
		gdb.Model(&models.Collection{}).Count(&collections)
		gdb.Model(&models.ApiRequest{}).Count(&requests)
		gdb.Model(&models.Environment{}).Count(&environments)
		gdb.Model(&models.RequestHistory{}).Count(&histories)
		gdb.Model(&models.CollectionSnapshot{}).Count(&snapshots)

		c.JSON(http.StatusOK, gin.H{
			"counts": gin.H{
				"users":               users,
				"workspaces":          workspaces,
				"collections":         collections,
				"requests":            requests,
				"environments":        environments,
				"requestHistories":    histories,
				"collectionSnapshots": snapshots,
			},
		})
	}
}

func AdminListUsers(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := strings.TrimSpace(c.Query("q"))
		tx := gdb.Order(`"createdAt" desc`).Limit(100)
		if q != "" {
			tx = tx.Where(`email ILIKE ? OR name ILIKE ?`, "%"+q+"%", "%"+q+"%")
		}
		var list []models.User
		_ = tx.Find(&list).Error
		c.JSON(http.StatusOK, list)
	}
}

func AdminDeleteUser(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_ = gdb.Delete(&models.User{}, "id = ?", c.Param("id")).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AdminListSnapshots(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if gdb == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"message": "Database not connected"})
			return
		}
		q := strings.TrimSpace(c.Query("q"))
		tx := gdb.Preload("Collection").Order(`"createdAt" desc`).Limit(100)
		if q != "" {
			tx = tx.Where(`version ILIKE ? OR note ILIKE ?`, "%"+q+"%", "%"+q+"%")
		}
		var snaps []models.CollectionSnapshot
		if err := tx.Find(&snaps).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, snaps)
	}
}

func AdminDeleteSnapshot(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_ = gdb.Delete(&models.CollectionSnapshot{}, "id = ?", c.Param("id")).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
