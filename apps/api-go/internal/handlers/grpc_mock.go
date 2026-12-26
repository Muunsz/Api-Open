package handlers

import (
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

type GrpcMockRule struct {
	ID       string `json:"id"`
	Service  string `json:"service"`
	Method   string `json:"method"`
	Response any    `json:"response"`
	Status   string `json:"status"`
}

var (
	grpcMockMu    sync.RWMutex
	grpcMockStore = map[string][]GrpcMockRule{}
)

func GrpcMockList() gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		grpcMockMu.RLock()
		list := grpcMockStore[wsID]
		grpcMockMu.RUnlock()
		if list == nil {
			list = []GrpcMockRule{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func GrpcMockSave() gin.HandlerFunc {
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
		c.JSON(http.StatusOK, gin.H{"ok": true, "count": len(body.Rules)})
	}
}

func GrpcMockInvoke() gin.HandlerFunc {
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
		grpcMockMu.RLock()
		rules := grpcMockStore[wsID]
		grpcMockMu.RUnlock()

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
