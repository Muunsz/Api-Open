package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func ListEnvironments(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if gdb == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"message": "Database not connected"})
			return
		}
		workspaceID := c.Param("workspaceId")
		if workspaceID == "" {
			workspaceID = c.Query("workspaceId")
		}
		q := gdb.Order(`"createdAt" asc`)
		if workspaceID != "" {
			q = q.Where(`"workspaceId" = ?`, workspaceID)
		}
		var envs []models.Environment
		if err := q.Find(&envs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, envs)
	}
}

func CreateEnvironment(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		var body struct {
			Name      string          `json:"name" binding:"required"`
			IsGlobal  bool            `json:"isGlobal"`
			Variables json.RawMessage `json:"variables"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		env := models.Environment{
			ID:          uuid.NewString(),
			WorkspaceID: wsID,
			Name:        strings.TrimSpace(body.Name),
			IsGlobal:    body.IsGlobal,
			Variables:   toJSONOrDefault(body.Variables, `[]`),
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		}
		if err := gdb.Create(&env).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, env)
	}
}

func UpdateEnvironment(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		updates := map[string]any{"updatedAt": time.Now()}
		if v, ok := body["name"]; ok {
			updates["name"] = v
		}
		if v, ok := body["isGlobal"]; ok {
			updates["isGlobal"] = v
		}
		if v, ok := body["variables"]; ok {
			if b, err := json.Marshal(v); err == nil {
				updates["variables"] = datatypes.JSON(b)
			}
		}
		if err := gdb.Model(&models.Environment{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		var env models.Environment
		_ = gdb.Where("id = ?", id).First(&env).Error
		c.JSON(http.StatusOK, env)
	}
}

func DeleteEnvironment(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		_ = gdb.Delete(&models.Environment{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func ListHistory(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		var list []models.RequestHistory
		if err := gdb.Where(`"workspaceId" = ?`, wsID).Order(`"createdAt" desc`).Limit(100).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateHistory(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		wsID := c.Param("workspaceId")
		var body struct {
			Method          string          `json:"method"`
			URL             string          `json:"url"`
			StatusCode      *int            `json:"statusCode"`
			DurationMs      *int            `json:"durationMs"`
			RequestSnapshot json.RawMessage `json:"requestSnapshot"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		item := models.RequestHistory{
			ID:              uuid.NewString(),
			WorkspaceID:     wsID,
			UserID:          u.ID,
			Method:          strings.ToUpper(strings.TrimSpace(body.Method)),
			URL:             body.URL,
			StatusCode:      body.StatusCode,
			DurationMs:      body.DurationMs,
			RequestSnapshot: toJSONOrDefault(body.RequestSnapshot, `{}`),
			CreatedAt:       time.Now(),
		}
		if err := gdb.Create(&item).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func ClearHistory(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		_ = gdb.Delete(&models.RequestHistory{}, `"workspaceId" = ?`, wsID).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func ListMonitors(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		var list []models.Monitor
		if err := gdb.Where(`"workspaceId" = ?`, wsID).Order(`"createdAt" desc`).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateMonitor(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		var body struct {
			CollectionID    string `json:"collectionId" binding:"required"`
			Name            string `json:"name" binding:"required"`
			IntervalMinutes int    `json:"intervalMinutes"`
			Enabled         *bool  `json:"enabled"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		interval := body.IntervalMinutes
		if interval <= 0 {
			interval = 60
		}
		enabled := true
		if body.Enabled != nil {
			enabled = *body.Enabled
		}
		mon := models.Monitor{
			ID:              uuid.NewString(),
			WorkspaceID:     wsID,
			CollectionID:    body.CollectionID,
			Name:            strings.TrimSpace(body.Name),
			IntervalMinutes: interval,
			Enabled:         enabled,
			CreatedAt:       time.Now(),
			UpdatedAt:       time.Now(),
		}
		if err := gdb.Create(&mon).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, mon)
	}
}

func ToggleMonitor(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var mon models.Monitor
		if err := gdb.Where("id = ?", id).First(&mon).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Monitor not found"})
			return
		}
		mon.Enabled = !mon.Enabled
		mon.UpdatedAt = time.Now()
		_ = gdb.Save(&mon).Error
		c.JSON(http.StatusOK, mon)
	}
}

func DeleteMonitor(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		_ = gdb.Delete(&models.Monitor{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func RunMonitor(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var mon models.Monitor
		if err := gdb.Where("id = ?", id).First(&mon).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Monitor not found"})
			return
		}
		var reqs []models.ApiRequest
		_ = gdb.Where(`"collectionId" = ?`, mon.CollectionID).Order(`"order" asc`).Find(&reqs).Error

		type runResult struct {
			RequestID  string `json:"requestId"`
			Name       string `json:"name"`
			Method     string `json:"method"`
			URL        string `json:"url"`
			Status     int    `json:"status"`
			DurationMs int64  `json:"durationMs"`
			OK         bool   `json:"ok"`
			Error      string `json:"error,omitempty"`
		}

		client := &http.Client{Timeout: 15 * time.Second}
		results := make([]runResult, 0, len(reqs))
		passed := 0
		failed := 0
		totalStart := time.Now()

		for _, r := range reqs {
			start := time.Now()
			target := strings.TrimSpace(r.URL)
			_, valErr := ValidateTargetURL(target)
			if target == "" || valErr != nil {
				failed++
				results = append(results, runResult{
					RequestID: r.ID, Name: r.Name, Method: r.Method, URL: r.URL,
					OK: false, Error: "Invalid or blocked URL",
				})
				continue
			}
			httpReq, err := http.NewRequest(r.Method, target, nil)
			if err != nil {
				failed++
				results = append(results, runResult{
					RequestID: r.ID, Name: r.Name, Method: r.Method, URL: r.URL,
					OK: false, Error: err.Error(),
				})
				continue
			}
			resp, err := client.Do(httpReq)
			dur := time.Since(start).Milliseconds()
			if err != nil {
				failed++
				results = append(results, runResult{
					RequestID: r.ID, Name: r.Name, Method: r.Method, URL: r.URL,
					DurationMs: dur, OK: false, Error: err.Error(),
				})
				continue
			}
			_ = resp.Body.Close()
			ok := resp.StatusCode >= 200 && resp.StatusCode < 400
			if ok {
				passed++
			} else {
				failed++
			}
			results = append(results, runResult{
				RequestID: r.ID, Name: r.Name, Method: r.Method, URL: r.URL,
				Status: resp.StatusCode, DurationMs: dur, OK: ok,
			})
		}

		now := time.Now()
		statusStr := "healthy"
		if failed > 0 && passed == 0 {
			statusStr = "failing"
		} else if failed > 0 {
			statusStr = "degraded"
		}
		mon.LastRunAt = &now
		mon.LastStatus = &statusStr
		mon.LastPassed = passed
		mon.LastFailed = failed
		mon.UpdatedAt = now
		_ = gdb.Save(&mon).Error

		c.JSON(http.StatusOK, gin.H{
			"ok":         failed == 0,
			"monitor":    mon,
			"total":      len(reqs),
			"passed":     passed,
			"failed":     failed,
			"durationMs": time.Since(totalStart).Milliseconds(),
			"results":    results,
		})
	}
}
