package handlers

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type ProxyExecuteRequest struct {
	Method      string            `json:"method"`
	URL         string            `json:"url" binding:"required"`
	Headers     map[string]string `json:"headers"`
	QueryParams map[string]string `json:"queryParams"`
	Body        struct {
		Mode    string `json:"mode"`
		Raw     string `json:"raw"`
		RawType string `json:"rawType"`
	} `json:"body"`
	Auth struct {
		Type     string `json:"type"`
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
		Key      string `json:"key"`
		Value    string `json:"value"`
		AddTo    string `json:"addTo"`
	} `json:"auth"`
	TimeoutMs int `json:"timeoutMs"`
}

func isPrivateOrLocalIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func ValidateTargetURL(rawURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("only http/https protocols are allowed")
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("missing hostname")
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return nil, fmt.Errorf("requests to private or local addresses are blocked")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isPrivateOrLocalIP(ip) {
			return nil, fmt.Errorf("requests to private or local IP addresses are blocked")
		}
		return u, nil
	}
	ips, err := net.LookupIP(host)
	if err == nil {
		for _, ip := range ips {
			if isPrivateOrLocalIP(ip) {
				return nil, fmt.Errorf("hostname resolves to private or local IP")
			}
		}
	}
	return u, nil
}

func ProxyExecute() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req ProxyExecuteRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}

		parsedURL, err := ValidateTargetURL(req.URL)
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
			return
		}

		q := parsedURL.Query()
		for k, v := range req.QueryParams {
			if k != "" {
				q.Set(k, v)
			}
		}
		if req.Auth.Type == "apikey" && req.Auth.AddTo == "query" && req.Auth.Key != "" {
			q.Set(req.Auth.Key, req.Auth.Value)
		}
		parsedURL.RawQuery = q.Encode()

		method := strings.ToUpper(strings.TrimSpace(req.Method))
		if method == "" {
			method = http.MethodGet
		}

		var bodyReader io.Reader
		if method != http.MethodGet && method != http.MethodHead && req.Body.Raw != "" {
			bodyReader = bytes.NewBufferString(req.Body.Raw)
		}

		timeout := 15 * time.Second
		if req.TimeoutMs > 0 && req.TimeoutMs <= 30000 {
			timeout = time.Duration(req.TimeoutMs) * time.Millisecond
		}

		httpReq, err := http.NewRequestWithContext(c.Request.Context(), method, parsedURL.String(), bodyReader)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}

		for k, v := range req.Headers {
			if k != "" {
				httpReq.Header.Set(k, v)
			}
		}

		switch req.Auth.Type {
		case "bearer":
			if req.Auth.Token != "" {
				httpReq.Header.Set("Authorization", "Bearer "+req.Auth.Token)
			}
		case "basic":
			creds := base64.StdEncoding.EncodeToString([]byte(req.Auth.Username + ":" + req.Auth.Password))
			httpReq.Header.Set("Authorization", "Basic "+creds)
		case "apikey":
			if req.Auth.AddTo != "query" && req.Auth.Key != "" {
				httpReq.Header.Set(req.Auth.Key, req.Auth.Value)
			}
		}

		client := &http.Client{Timeout: timeout}
		start := time.Now()
		resp, err := client.Do(httpReq)
		durationMs := time.Since(start).Milliseconds()
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{
				"message":    err.Error(),
				"durationMs": durationMs,
			})
			return
		}
		defer resp.Body.Close()

		const maxBytes = 10 * 1024 * 1024
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
			return
		}

		respHeaders := make(map[string]string, len(resp.Header))
		for k, vals := range resp.Header {
			respHeaders[k] = strings.Join(vals, ", ")
		}

		c.JSON(http.StatusOK, gin.H{
			"statusCode": resp.StatusCode,
			"statusText": http.StatusText(resp.StatusCode),
			"headers":    respHeaders,
			"body":       string(respBytes),
			"sizeBytes":  len(respBytes),
			"durationMs": durationMs,
		})
	}
}
