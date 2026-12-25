package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type webhookEvent struct {
	ID        string            `json:"id"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	Query     map[string]string `json:"query"`
	Body      string            `json:"body"`
	Timestamp string            `json:"timestamp"`
}

type recordedEntry struct {
	ID           string            `json:"id"`
	Method       string            `json:"method"`
	URL          string            `json:"url"`
	Headers      map[string]string `json:"headers"`
	Body         string            `json:"body"`
	StatusCode   int               `json:"statusCode"`
	DurationMs   int64             `json:"durationMs"`
	ResponseBody string            `json:"responseBody"`
	Timestamp    string            `json:"timestamp"`
}

var (
	proxyMemMu       sync.RWMutex
	webhookBinsStore = make(map[string][]webhookEvent)
	recordedStore    = make(map[string][]recordedEntry)
)

func ProxyImage() gin.HandlerFunc {
	return func(c *gin.Context) {
		rawURL := strings.TrimSpace(c.Query("url"))
		parsed, err := ValidateTargetURL(rawURL)
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
			return
		}
		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Get(parsed.String())
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
			return
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
		ct := resp.Header.Get("Content-Type")
		if ct == "" {
			ct = "image/png"
		}
		c.Header("Cache-Control", "public, max-age=3600")
		c.Header("Cross-Origin-Resource-Policy", "cross-origin")
		c.Data(resp.StatusCode, ct, data)
	}
}

func ProxyFetchSpec() gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			URL string `json:"url" binding:"required"`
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
		client := &http.Client{Timeout: 12 * time.Second}
		resp, err := client.Get(parsed.String())
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
			return
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
		c.JSON(http.StatusOK, gin.H{
			"content":     string(data),
			"contentType": resp.Header.Get("Content-Type"),
		})
	}
}

func ProxyGitImport() gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			RepoURL string `json:"repoUrl" binding:"required"`
			Branch  string `json:"branch"`
			SubPath string `json:"subPath"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		rawURL := strings.TrimSpace(body.RepoURL)
		parsed, err := ValidateTargetURL(rawURL)
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
			return
		}

		client := &http.Client{Timeout: 12 * time.Second}
		if strings.Contains(parsed.Host, "github.com") && !strings.Contains(parsed.Path, "/blob/") {
			parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
			if len(parts) >= 2 {
				owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
				branch := strings.TrimSpace(body.Branch)
				if branch == "" {
					branch = "main"
				}
				sub := strings.Trim(body.SubPath, "/")
				apiURL := "https://api.github.com/repos/" + owner + "/" + repo + "/contents/" + sub + "?ref=" + branch
				req, _ := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, apiURL, nil)
				req.Header.Set("User-Agent", "Api-Open-Go")
				resp, err := client.Do(req)
				if err == nil && resp.StatusCode == http.StatusOK {
					defer resp.Body.Close()
					var entries []struct {
						Name        string `json:"name"`
						Path        string `json:"path"`
						Type        string `json:"type"`
						DownloadURL string `json:"download_url"`
					}
					if err := json.NewDecoder(resp.Body).Decode(&entries); err == nil {
						var files []gin.H
						for _, e := range entries {
							if e.Type == "file" && (strings.HasSuffix(e.Name, ".json") || strings.HasSuffix(e.Name, ".yaml") || strings.HasSuffix(e.Name, ".yml")) && e.DownloadURL != "" {
								if r2, err := client.Get(e.DownloadURL); err == nil {
									b, _ := io.ReadAll(io.LimitReader(r2.Body, 2*1024*1024))
									r2.Body.Close()
									files = append(files, gin.H{"path": e.Path, "name": e.Name, "content": string(b)})
								}
							}
						}
						c.JSON(http.StatusOK, gin.H{"files": files})
						return
					}
				}
			}
		}

		resp, err := client.Get(parsed.String())
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		c.JSON(http.StatusOK, gin.H{
			"files": []gin.H{{"path": parsed.Path, "name": "imported.json", "content": string(b)}},
		})
	}
}

func WebhookCapture() gin.HandlerFunc {
	return func(c *gin.Context) {
		binID := c.Param("binId")
		bodyBytes, _ := io.ReadAll(io.LimitReader(c.Request.Body, 1024*1024))
		hdrs := make(map[string]string, len(c.Request.Header))
		for k, v := range c.Request.Header {
			hdrs[k] = strings.Join(v, ", ")
		}
		q := make(map[string]string)
		for k, v := range c.Request.URL.Query() {
			q[k] = strings.Join(v, ", ")
		}
		evt := webhookEvent{
			ID:        uuid.NewString(),
			Method:    c.Request.Method,
			Headers:   hdrs,
			Query:     q,
			Body:      string(bodyBytes),
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		}
		proxyMemMu.Lock()
		list := append([]webhookEvent{evt}, webhookBinsStore[binID]...)
		if len(list) > 50 {
			list = list[:50]
		}
		webhookBinsStore[binID] = list
		proxyMemMu.Unlock()
		c.JSON(http.StatusOK, gin.H{"ok": true, "binId": binID, "event": evt})
	}
}

func WebhookListEvents() gin.HandlerFunc {
	return func(c *gin.Context) {
		binID := c.Param("binId")
		proxyMemMu.RLock()
		list := webhookBinsStore[binID]
		proxyMemMu.RUnlock()
		if list == nil {
			list = []webhookEvent{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func WebhookClearEvents() gin.HandlerFunc {
	return func(c *gin.Context) {
		binID := c.Param("binId")
		proxyMemMu.Lock()
		delete(webhookBinsStore, binID)
		proxyMemMu.Unlock()
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func RecorderList() gin.HandlerFunc {
	return func(c *gin.Context) {
		sid := c.Param("sessionId")
		proxyMemMu.RLock()
		list := recordedStore[sid]
		proxyMemMu.RUnlock()
		if list == nil {
			list = []recordedEntry{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func RecorderClear() gin.HandlerFunc {
	return func(c *gin.Context) {
		sid := c.Param("sessionId")
		proxyMemMu.Lock()
		delete(recordedStore, sid)
		proxyMemMu.Unlock()
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func RecorderForward() gin.HandlerFunc {
	return func(c *gin.Context) {
		sid := c.Param("sessionId")
		targetURL := strings.TrimSpace(c.Query("target"))
		if targetURL == "" {
			targetURL = strings.TrimSpace(c.GetHeader("x-target-url"))
		}
		parsed, err := ValidateTargetURL(targetURL)
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
			return
		}
		bodyBytes, _ := io.ReadAll(io.LimitReader(c.Request.Body, 2*1024*1024))
		req, err := http.NewRequestWithContext(c.Request.Context(), c.Request.Method, parsed.String(), bytes.NewReader(bodyBytes))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		start := time.Now()
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		dur := time.Since(start).Milliseconds()
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
			return
		}
		defer resp.Body.Close()
		respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))

		hdrs := make(map[string]string, len(c.Request.Header))
		for k, v := range c.Request.Header {
			hdrs[k] = strings.Join(v, ", ")
		}
		entry := recordedEntry{
			ID:           uuid.NewString(),
			Method:       c.Request.Method,
			URL:          parsed.String(),
			Headers:      hdrs,
			Body:         string(bodyBytes),
			StatusCode:   resp.StatusCode,
			DurationMs:   dur,
			ResponseBody: string(respBytes),
			Timestamp:    time.Now().UTC().Format(time.RFC3339),
		}
		proxyMemMu.Lock()
		list := append([]recordedEntry{entry}, recordedStore[sid]...)
		if len(list) > 50 {
			list = list[:50]
		}
		recordedStore[sid] = list
		proxyMemMu.Unlock()

		c.Data(resp.StatusCode, resp.Header.Get("Content-Type"), respBytes)
	}
}
