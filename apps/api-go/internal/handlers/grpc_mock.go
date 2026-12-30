package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type GrpcMockRule struct {
	ID       string `json:"id"`
	Service  string `json:"service"`
	Method   string `json:"method"`
	Response any    `json:"response"`
	Status   string `json:"status"`
}

var (
	grpcMockMu          sync.RWMutex
	grpcMockStore       = map[string][]GrpcMockRule{}
	grpcMockMigrateOnce sync.Once
)

func ensureGrpcMockTable(gdb *gorm.DB) {
	if gdb == nil {
		return
	}
	grpcMockMigrateOnce.Do(func() {
		_ = gdb.AutoMigrate(&models.WorkspaceGrpcMock{})
	})
}

func loadGrpcMockRules(gdb *gorm.DB, wsID string) []GrpcMockRule {
	if gdb != nil {
		ensureGrpcMockTable(gdb)
		var rec models.WorkspaceGrpcMock
		if err := gdb.Where(`"workspaceId" = ?`, wsID).First(&rec).Error; err == nil && len(rec.Rules) > 0 {
			var rules []GrpcMockRule
			if json.Unmarshal(rec.Rules, &rules) == nil {
				return rules
			}
		}
	}
	grpcMockMu.RLock()
	list := grpcMockStore[wsID]
	grpcMockMu.RUnlock()
	if list == nil {
		return []GrpcMockRule{}
	}
	return list
}

func GrpcMockList(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		c.JSON(http.StatusOK, loadGrpcMockRules(gdb, wsID))
	}
}

func GrpcMockSave(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		var body struct {
			Rules []GrpcMockRule `json:"rules" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		grpcMockMu.Lock()
		grpcMockStore[wsID] = body.Rules
		grpcMockMu.Unlock()

		if gdb != nil {
			ensureGrpcMockTable(gdb)
			raw, _ := json.Marshal(body.Rules)
			rec := models.WorkspaceGrpcMock{
				WorkspaceID: wsID,
				Rules:       datatypes.JSON(raw),
				UpdatedAt:   time.Now(),
			}
			if err := gdb.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "workspaceId"}},
				DoUpdates: clause.AssignmentColumns([]string{"rules", "updatedAt"}),
			}).Create(&rec).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "count": len(body.Rules)})
	}
}

func GrpcMockInvoke(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		var body struct {
			Service string `json:"service" binding:"required"`
			Method  string `json:"method" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		rules := loadGrpcMockRules(gdb, wsID)

		for _, r := range rules {
			if strings.EqualFold(r.Service, body.Service) && strings.EqualFold(r.Method, body.Method) {
				c.JSON(http.StatusOK, gin.H{
					"matched":  true,
					"status":   r.Status,
					"response": r.Response,
				})
				return
			}
		}
		c.JSON(http.StatusNotFound, gin.H{
			"matched": false,
			"message": "No gRPC mock rule matched " + body.Service + "/" + body.Method,
		})
	}
}
