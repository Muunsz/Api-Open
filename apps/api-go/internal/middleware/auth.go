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
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

type cachedAuthEntry struct {
	user      AuthUser
	expiresAt time.Time
}

var authTokenCache sync.Map // map[string]cachedAuthEntry (key = sha256 hex of bearer token)

func hashBearerToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func verifySupabaseJWTLocally(token string) (AuthUser, int64, bool) {
	secret := strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET"))
	if secret == "" {
		return AuthUser{}, 0, false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return AuthUser{}, 0, false
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return AuthUser{}, 0, false
	}
	var hdr struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(headerBytes, &hdr); err != nil || hdr.Alg != "HS256" {
		return AuthUser{}, 0, false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[2]), []byte(expectedSig)) {
		return AuthUser{}, 0, false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return AuthUser{}, 0, false
	}
	var claims struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
		Exp   int64  `json:"exp"`
	}
	if err := json.Unmarshal(payloadBytes, &claims); err != nil || claims.Sub == "" {
		return AuthUser{}, 0, false
	}
	if claims.Exp > 0 && time.Now().Unix() >= claims.Exp {
		return AuthUser{}, 0, false
	}
	return AuthUser{ID: claims.Sub, Email: claims.Email}, claims.Exp, true
}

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

		tokenHash := hashBearerToken(token)
		if cached, ok := authTokenCache.Load(tokenHash); ok {
			if entry, valid := cached.(cachedAuthEntry); valid && time.Now().Before(entry.expiresAt) {
				c.Set("authUser", entry.user)
				c.Next()
				return
			}
			authTokenCache.Delete(tokenHash)
		}

		if localUser, exp, ok := verifySupabaseJWTLocally(token); ok {
			if gdb != nil {
				var existing models.User
				if err := gdb.Select("id").Where("id = ?", localUser.ID).First(&existing).Error; err != nil {
					_ = gdb.Create(&models.User{
						ID:    localUser.ID,
						Email: localUser.Email,
					}).Error
				}
			}
			ttl := time.Now().Add(60 * time.Second)
			if exp > 0 {
				if expTime := time.Unix(exp, 0); expTime.Before(ttl) {
					ttl = expTime
				}
			}
			authTokenCache.Store(tokenHash, cachedAuthEntry{user: localUser, expiresAt: ttl})
			c.Set("authUser", localUser)
			c.Next()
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
			if err := gdb.Select("id").Where("id = ?", sbUser.ID).First(&existing).Error; err != nil {
				_ = gdb.Create(&models.User{
					ID:    sbUser.ID,
					Email: sbUser.Email,
				}).Error
			}
		}

		authUser := AuthUser{ID: sbUser.ID, Email: sbUser.Email}
		authTokenCache.Store(tokenHash, cachedAuthEntry{
			user:      authUser,
			expiresAt: time.Now().Add(60 * time.Second),
		})
		c.Set("authUser", authUser)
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
