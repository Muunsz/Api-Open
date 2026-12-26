package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// McpProxy forwards a JSON-RPC 2.0 request to an HTTP/SSE MCP server.
func McpProxy() gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			URL     string            `json:"url" binding:"required"`
			Method  string            `json:"method" binding:"required"`
			Params  any               `json:"params"`
			Headers map[string]string `json:"headers"`
			ID      any               `json:"id"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		parsed, err := ValidateTargetURL(body.URL)
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
			return
		}

		reqID := body.ID
		if reqID == nil {
			reqID = 1
		}
		rpcPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      reqID,
			"method":  strings.TrimSpace(body.Method),
		}
		if body.Params != nil {
			rpcPayload["params"] = body.Params
		}
		rawBytes, _ := json.Marshal(rpcPayload)

		req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, parsed.String(), bytes.NewReader(rawBytes))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for k, v := range body.Headers {
			if strings.TrimSpace(k) != "" {
				req.Header.Set(k, v)
			}
		}

		start := time.Now()
		client := &http.Client{Timeout: 20 * time.Second}
		resp, err := client.Do(req)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"message": err.Error(), "durationMs": elapsed})
			return
		}
		defer resp.Body.Close()

		respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		c.JSON(http.StatusOK, gin.H{
			"statusCode":  resp.StatusCode,
			"contentType": resp.Header.Get("Content-Type"),
			"durationMs":  elapsed,
			"body":        string(respBytes),
		})
	}
}
