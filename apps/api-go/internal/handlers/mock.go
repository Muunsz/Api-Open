package handlers

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

type mockExample struct {
	Name       string            `json:"name"`
	StatusCode int               `json:"statusCode"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
}

var schemeHostRegex = regexp.MustCompile(`^(https?://[^/]+|\{\{[^}]+\}\})`)

func normalizeMockPath(rawURL string) string {
	cleaned := strings.Split(strings.Split(rawURL, "?")[0], "#")[0]
	cleaned = strings.TrimSpace(cleaned)
	afterHost := schemeHostRegex.ReplaceAllString(cleaned, "")
	if afterHost == "" {
		return "/"
	}
	if strings.HasPrefix(afterHost, "/") {
		return afterHost
	}
	return "/" + afterHost
}

func pathMatchesMock(template, actual string) bool {
	splitNonEmpty := func(s string) []string {
		var parts []string
		for _, p := range strings.Split(s, "/") {
			if p != "" {
				parts = append(parts, p)
			}
		}
		return parts
	}
	tParts := splitNonEmpty(template)
	aParts := splitNonEmpty(actual)
	if len(tParts) != len(aParts) {
		return false
	}
	for i, seg := range tParts {
		if strings.HasPrefix(seg, ":") || (strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}")) {
			if aParts[i] == "" {
				return false
			}
			continue
		}
		if seg != aParts[i] {
			return false
		}
	}
	return true
}

func MockHandler(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if gdb == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"mockError": "Database not connected"})
			return
		}
		collectionID := c.Param("collectionId")
		rawPath := c.Param("path")
		if rawPath == "" {
			rawPath = "/"
		}

		var allCols []models.Collection
		if err := gdb.Preload("Requests").Find(&allCols).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"mockError": err.Error()})
			return
		}

		allowed := map[string]bool{collectionID: true}
		added := true
		for added {
			added = false
			for _, col := range allCols {
				if col.ParentID != nil && allowed[*col.ParentID] && !allowed[col.ID] {
					allowed[col.ID] = true
					added = true
				}
			}
		}

		method := strings.ToUpper(c.Request.Method)
		var matched *models.ApiRequest
		for _, col := range allCols {
			if !allowed[col.ID] {
				continue
			}
			for i := range col.Requests {
				r := &col.Requests[i]
				if strings.ToUpper(r.Method) == method && pathMatchesMock(normalizeMockPath(r.URL), rawPath) {
					matched = r
					break
				}
			}
			if matched != nil {
				break
			}
		}

		if matched == nil {
			c.JSON(http.StatusNotFound, gin.H{
				"mockError": "No matching endpoint found in collection",
				"method":    method,
				"path":      rawPath,
			})
			return
		}

		if delayStr := c.GetHeader("x-mock-delay"); delayStr != "" {
			if delayMs, err := strconv.Atoi(delayStr); err == nil && delayMs > 0 && delayMs <= 10000 {
				time.Sleep(time.Duration(delayMs) * time.Millisecond)
			}
		}

		var examples []mockExample
		_ = json.Unmarshal(matched.Examples, &examples)

		selected := mockExample{StatusCode: http.StatusOK, Body: "{}"}
		if len(examples) > 0 {
			selected = examples[0]
			if wantName := strings.TrimSpace(c.GetHeader("x-mock-response-name")); wantName != "" {
				for _, ex := range examples {
					if strings.EqualFold(ex.Name, wantName) {
						selected = ex
						break
					}
				}
			}
		}

		status := selected.StatusCode
		if status <= 0 {
			status = http.StatusOK
		}
		if overrideStr := c.GetHeader("x-mock-status"); overrideStr != "" {
			if code, err := strconv.Atoi(overrideStr); err == nil && code >= 100 && code <= 599 {
				status = code
			}
		}

		for k, v := range selected.Headers {
			c.Header(k, v)
		}
		if c.Writer.Header().Get("Content-Type") == "" {
			c.Header("Content-Type", "application/json")
		}
		c.String(status, selected.Body)
	}
}
