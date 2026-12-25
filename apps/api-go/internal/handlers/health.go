package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func Health(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		dbStatus := "disconnected"
		if gdb != nil {
			if sqlDB, err := gdb.DB(); err == nil {
				if err := sqlDB.Ping(); err == nil {
					dbStatus = "ok"
				}
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"status":    "ok",
			"service":   "api-open-backend-go",
			"database":  dbStatus,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	}
}
