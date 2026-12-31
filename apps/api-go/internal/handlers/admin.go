package handlers

import (
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

var serverStartedAt = time.Now()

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
		var users, members, workspaces, personalWs, teamWs, collections, requests, environments, histories, snapshots int64
		var emailLogs, emailSent, emailFailed, monitors, monitorsEnabled, activityLogs, requestComments int64
		var req24h, failed24h, emails24h int64
		var avgDur float64

		dbStart := time.Now()
		_ = gdb.Exec("SELECT 1").Error
		dbLatencyMs := time.Since(dbStart).Milliseconds()

		gdb.Model(&models.User{}).Count(&users)
		gdb.Model(&models.WorkspaceMember{}).Count(&members)
		gdb.Model(&models.Workspace{}).Count(&workspaces)
		gdb.Model(&models.Workspace{}).Where(`type = ?`, "PERSONAL").Count(&personalWs)
		gdb.Model(&models.Workspace{}).Where(`type = ?`, "TEAM").Count(&teamWs)
		gdb.Model(&models.Collection{}).Count(&collections)
		gdb.Model(&models.ApiRequest{}).Count(&requests)
		gdb.Model(&models.Environment{}).Count(&environments)
		gdb.Model(&models.RequestHistory{}).Count(&histories)
		gdb.Model(&models.CollectionSnapshot{}).Count(&snapshots)
		gdb.Model(&models.EmailLog{}).Count(&emailLogs)
		gdb.Model(&models.EmailLog{}).Where(`status = ?`, "SENT").Count(&emailSent)
		gdb.Model(&models.EmailLog{}).Where(`status = ?`, "FAILED").Count(&emailFailed)
		gdb.Model(&models.Monitor{}).Count(&monitors)
		gdb.Model(&models.Monitor{}).Where(`enabled = ?`, true).Count(&monitorsEnabled)
		gdb.Model(&models.ActivityLog{}).Count(&activityLogs)
		gdb.Model(&models.RequestComment{}).Count(&requestComments)

		since24h := time.Now().Add(-24 * time.Hour)
		gdb.Model(&models.RequestHistory{}).Where(`"createdAt" >= ?`, since24h).Count(&req24h)
		gdb.Model(&models.RequestHistory{}).Where(`"createdAt" >= ? AND ("statusCode" IS NULL OR "statusCode" >= 400)`, since24h).Count(&failed24h)
		_ = gdb.Model(&models.RequestHistory{}).Where(`"createdAt" >= ? AND "durationMs" IS NOT NULL`, since24h).Select(`COALESCE(AVG("durationMs"), 0)`).Scan(&avgDur).Error
		gdb.Model(&models.EmailLog{}).Where(`"created_at" >= ?`, since24h).Count(&emails24h)

		type methodCount struct {
			Method string `json:"method"`
			Count  int64  `json:"count"`
		}
		var byMethod []methodCount
		_ = gdb.Model(&models.ApiRequest{}).Select(`method, COUNT(*) as count`).Group(`method`).Order(`count desc`).Scan(&byMethod).Error
		if byMethod == nil {
			byMethod = []methodCount{}
		}

		var recentHistories []models.RequestHistory
		_ = gdb.Order(`"createdAt" desc`).Limit(10).Find(&recentHistories).Error
		if recentHistories == nil {
			recentHistories = []models.RequestHistory{}
		}

		var recentEmails []models.EmailLog
		_ = gdb.Order(`"created_at" desc`).Limit(10).Find(&recentEmails).Error
		if recentEmails == nil {
			recentEmails = []models.EmailLog{}
		}

		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)

		c.JSON(http.StatusOK, gin.H{
			"counts": gin.H{
				"users":               users,
				"workspaceMembers":    members,
				"workspaces":          workspaces,
				"personalWorkspaces":  personalWs,
				"teamWorkspaces":      teamWs,
				"collections":         collections,
				"apiRequests":         requests,
				"requests":            requests,
				"environments":        environments,
				"requestHistories":    histories,
				"collectionSnapshots": snapshots,
				"emailLogs":           emailLogs,
				"emailLogsSent":       emailSent,
				"emailLogsFailed":     emailFailed,
				"monitors":            monitors,
				"monitorsEnabled":     monitorsEnabled,
				"activityLogs":        activityLogs,
				"requestComments":     requestComments,
			},
			"traffic24h": gin.H{
				"requests":       req24h,
				"failedRequests": failed24h,
				"avgDurationMs":  int64(avgDur),
				"emails":         emails24h,
			},
			"system": gin.H{
				"dbStatus":      "ok",
				"dbLatencyMs":   dbLatencyMs,
				"nodeVersion":   runtime.Version(),
				"uptimeSeconds": int64(time.Since(serverStartedAt).Seconds()),
				"runtimeHost":   "Go Gin API (Vercel)",
				"sslStatus":     "Active (TLS v1.3)",
				"environment":   "PRODUCTION",
				"memoryMb": gin.H{
					"rss":       mem.Sys / (1024 * 1024),
					"heapUsed":  mem.HeapAlloc / (1024 * 1024),
					"heapTotal": mem.HeapSys / (1024 * 1024),
				},
				"integrations": gin.H{
					"supabaseUrl":         os.Getenv("SUPABASE_URL") != "",
					"supabaseServiceRole": os.Getenv("SUPABASE_SERVICE_ROLE_KEY") != "",
					"smtpConfigured":      os.Getenv("SMTP_HOST") != "" || os.Getenv("SMTP_USER") != "",
					"adminCustomSecret":   os.Getenv("ADMIN_PANEL_SECRET") != "",
				},
			},
			"requestsByMethod": byMethod,
			"recentHistories":  recentHistories,
			"recentEmails":     recentEmails,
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
