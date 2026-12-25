package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

func AdminListWorkspaces(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := strings.TrimSpace(c.Query("q"))
		var list []models.Workspace
		tx := gdb.Preload("Owner").Order(`"createdAt" desc`).Limit(100)
		if q != "" {
			like := "%" + q + "%"
			tx = tx.Where("name ILIKE ?", like)
		}
		if err := tx.Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminToggleWorkspaceType(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var ws models.Workspace
		if err := gdb.Where("id = ?", id).First(&ws).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Workspace not found"})
			return
		}
		if ws.Type == "TEAM" {
			ws.Type = "PERSONAL"
		} else {
			ws.Type = "TEAM"
		}
		ws.UpdatedAt = time.Now()
		_ = gdb.Save(&ws).Error
		c.JSON(http.StatusOK, ws)
	}
}

func AdminDeleteWorkspace(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		_ = gdb.Delete(&models.Workspace{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AdminListCollections(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := strings.TrimSpace(c.Query("q"))
		var list []models.Collection
		tx := gdb.Order(`"createdAt" desc`).Limit(100)
		if q != "" {
			tx = tx.Where("name ILIKE ?", "%"+q+"%")
		}
		if err := tx.Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminDeleteCollection(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		_ = gdb.Delete(&models.Collection{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AdminListRequests(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := strings.TrimSpace(c.Query("q"))
		var list []models.ApiRequest
		tx := gdb.Order(`"createdAt" desc`).Limit(100)
		if q != "" {
			like := "%" + q + "%"
			tx = tx.Where("name ILIKE ? OR url ILIKE ?", like, like)
		}
		if err := tx.Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminDeleteRequest(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		_ = gdb.Delete(&models.ApiRequest{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AdminListHistories(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var list []models.RequestHistory
		if err := gdb.Preload("User").Order(`"createdAt" desc`).Limit(100).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminPurgeHistories(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_ = gdb.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.RequestHistory{}).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AdminListActivities(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var list []models.ActivityLog
		if err := gdb.Preload("User").Order(`"createdAt" desc`).Limit(100).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminPurgeActivities(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_ = gdb.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.ActivityLog{}).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AdminListEmails(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var list []models.EmailLog
		if err := gdb.Order(`"createdAt" desc`).Limit(100).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminPurgeEmails(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_ = gdb.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.EmailLog{}).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AdminListMonitors(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var list []models.Monitor
		if err := gdb.Order(`"createdAt" desc`).Limit(100).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminToggleMonitor(gdb *gorm.DB) gin.HandlerFunc {
	return ToggleMonitor(gdb)
}

func AdminDeleteMonitor(gdb *gorm.DB) gin.HandlerFunc {
	return DeleteMonitor(gdb)
}

func AdminListEnvironments(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var list []models.Environment
		if err := gdb.Order(`"createdAt" desc`).Limit(100).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminDeleteEnvironment(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		_ = gdb.Delete(&models.Environment{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AdminListComments(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var list []models.RequestComment
		if err := gdb.Preload("User").Order(`"createdAt" desc`).Limit(100).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AdminDeleteComment(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		_ = gdb.Delete(&models.RequestComment{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
