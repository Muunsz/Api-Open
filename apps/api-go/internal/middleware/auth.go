package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

type AuthUser struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type supabaseUserResp struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

func RequireSupabaseAuth(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := strings.TrimSpace(c.GetHeader("X-API-Key"))
		authHeader := c.GetHeader("Authorization")
		if apiKey == "" && strings.HasPrefix(authHeader, "Bearer ao_live_") {
			apiKey = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		}
		if apiKey != "" && gdb != nil {
			sum := sha256.Sum256([]byte(apiKey))
			hash := hex.EncodeToString(sum[:])
			var keyRec models.WorkspaceApiKey
			if err := gdb.Where(`"keyHash" = ?`, hash).First(&keyRec).Error; err == nil {
				now := time.Now().UTC()
				_ = gdb.Model(&keyRec).Update("lastUsedAt", now).Error
				c.Set("authUser", AuthUser{
					ID:    keyRec.CreatedBy,
					Email: "service-account@" + keyRec.WorkspaceID,
				})
				c.Set("serviceAccountWorkspaceId", keyRec.WorkspaceID)
				c.Set("serviceAccountRole", keyRec.Role)
				c.Next()
				return
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Invalid API key"})
			return
		}

		if !strings.HasPrefix(authHeader, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Missing bearer token"})
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Empty bearer token"})
			return
		}

		sbURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
		sbAnon := os.Getenv("SUPABASE_ANON_KEY")
		if sbURL == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "SUPABASE_URL not configured"})
			return
		}

		req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, sbURL+"/auth/v1/user", nil)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Invalid auth request"})
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if sbAnon != "" {
			req.Header.Set("apikey", sbAnon)
		}

		client := &http.Client{Timeout: 8 * time.Second}
		resp, err := client.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				resp.Body.Close()
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Invalid or expired session token"})
			return
		}
		defer resp.Body.Close()

		var sbUser supabaseUserResp
		if err := json.NewDecoder(resp.Body).Decode(&sbUser); err != nil || sbUser.ID == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Failed to resolve user"})
			return
		}

		if gdb != nil {
			var existing models.User
			if err := gdb.Where("id = ?", sbUser.ID).First(&existing).Error; err != nil {
				_ = gdb.Create(&models.User{
					ID:    sbUser.ID,
					Email: sbUser.Email,
				}).Error
			}
		}

		c.Set("authUser", AuthUser{ID: sbUser.ID, Email: sbUser.Email})
		c.Next()
	}
}

func GetAuthUser(c *gin.Context) (AuthUser, bool) {
	v, ok := c.Get("authUser")
	if !ok {
		return AuthUser{}, false
	}
	u, ok := v.(AuthUser)
	return u, ok
}

func adminSecret() []byte {
	sec := os.Getenv("ADMIN_PANEL_SECRET")
	if sec == "" {
		sec = os.Getenv("ADMIN_PASSWORD")
	}
	if sec == "" {
		sec = "api-open-dev-admin-secret"
	}
	return []byte(sec)
}

func SignAdminToken(username string, ttl time.Duration) string {
	exp := time.Now().Add(ttl).Unix()
	payload := username + ":" + strconv.FormatInt(exp, 10)
	mac := hmac.New(sha256.New, adminSecret())
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + sig
}

func RequireAdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		tok := c.GetHeader("X-Admin-Token")
		if tok == "" {
			tok = strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
		}
		parts := strings.Split(tok, ".")
		if len(parts) != 2 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Invalid admin token"})
			return
		}
		rawPayload, err := base64.RawURLEncoding.DecodeString(parts[0])
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Malformed admin token"})
			return
		}
		mac := hmac.New(sha256.New, adminSecret())
		mac.Write(rawPayload)
		expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Invalid admin signature"})
			return
		}
		fields := strings.Split(string(rawPayload), ":")
		if len(fields) != 2 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Invalid admin payload"})
			return
		}
		exp, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || time.Now().Unix() > exp {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Admin token expired"})
			return
		}
		c.Set("adminUser", fields[0])
		c.Next()
	}
}
