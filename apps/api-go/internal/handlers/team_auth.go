package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

func ListWorkspaceMembers(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		var members []models.WorkspaceMember
		if err := gdb.Preload("User").Where(`"workspaceId" = ?`, wsID).Find(&members).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, members)
	}
}

func InviteWorkspaceMember(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		wsID := c.Param("workspaceId")
		var body struct {
			Email string `json:"email" binding:"required"`
			Role  string `json:"role"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		role := strings.ToUpper(strings.TrimSpace(body.Role))
		if role != "OWNER" && role != "VIEWER" {
			role = "EDITOR"
		}
		email := strings.ToLower(strings.TrimSpace(body.Email))
		var targetUser models.User
		var targetUserID *string
		if err := gdb.Where("LOWER(email) = ?", email).First(&targetUser).Error; err == nil {
			targetUserID = &targetUser.ID
		}
		inv := models.WorkspaceInvitation{
			ID:           uuid.NewString(),
			WorkspaceID:  wsID,
			Email:        email,
			UserID:       targetUserID,
			InviterID:    u.ID,
			InviterLabel: u.Email,
			Role:         role,
			Status:       "PENDING",
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		}
		if err := gdb.Create(&inv).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, inv)
	}
}

func ListPendingInvitations(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		var list []models.WorkspaceInvitation
		if err := gdb.Where(`status = 'PENDING' AND (LOWER(email) = ? OR "userId" = ?)`, strings.ToLower(u.Email), u.ID).
			Order(`"createdAt" desc`).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AcceptInvitation(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		invID := c.Param("invitationId")
		var inv models.WorkspaceInvitation
		if err := gdb.Where("id = ?", invID).First(&inv).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Invitation not found"})
			return
		}
		err := gdb.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&models.WorkspaceInvitation{}).Where("id = ?", inv.ID).
				Updates(map[string]any{"status": "ACCEPTED", "userId": u.ID, "updatedAt": time.Now()}).Error; err != nil {
				return err
			}
			var existing models.WorkspaceMember
			if err := tx.Where(`"workspaceId" = ? AND "userId" = ?`, inv.WorkspaceID, u.ID).First(&existing).Error; err != nil {
				return tx.Create(&models.WorkspaceMember{
					ID:          uuid.NewString(),
					WorkspaceID: inv.WorkspaceID,
					UserID:      u.ID,
					Role:        inv.Role,
					CreatedAt:   time.Now(),
				}).Error
			}
			return nil
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func DeclineInvitation(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		invID := c.Param("invitationId")
		_ = gdb.Model(&models.WorkspaceInvitation{}).Where("id = ?", invID).
			Updates(map[string]any{"status": "DECLINED", "updatedAt": time.Now()}).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func UpdateMemberRole(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		memberID := c.Param("memberId")
		var body struct {
			Role string `json:"role" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		_ = gdb.Model(&models.WorkspaceMember{}).Where("id = ?", memberID).Update("role", strings.ToUpper(body.Role)).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func RemoveMember(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		memberID := c.Param("memberId")
		_ = gdb.Delete(&models.WorkspaceMember{}, "id = ?", memberID).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func ListEmailLogs(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		var list []models.EmailLog
		_ = gdb.Where("user_id = ? OR LOWER(\"to\") = ?", u.ID, strings.ToLower(u.Email)).
			Order("created_at desc").Limit(100).Find(&list).Error
		c.JSON(http.StatusOK, list)
	}
}

func AuthResetPassword(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Email      string `json:"email" binding:"required"`
			RedirectTo string `json:"redirectTo"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		sbURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
		sbAnon := os.Getenv("SUPABASE_ANON_KEY")
		if sbURL == "" {
			c.JSON(http.StatusOK, gin.H{"handled": false})
			return
		}
		payload, _ := json.Marshal(map[string]string{"email": body.Email, "redirect_to": body.RedirectTo})
		req, _ := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, sbURL+"/auth/v1/recover", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if sbAnon != "" {
			req.Header.Set("apikey", sbAnon)
		}
		resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
			return
		}
		resp.Body.Close()
		if gdb != nil {
			_ = gdb.Create(&models.EmailLog{
				ID:        uuid.NewString(),
				To:        body.Email,
				Subject:   "Password Reset",
				Category:  "password_reset",
				Status:    "sent",
				CreatedAt: time.Now(),
			}).Error
		}
		c.JSON(http.StatusOK, gin.H{"handled": true})
	}
}

func AuthDeleteAccount(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		if gdb != nil {
			_ = gdb.Delete(&models.User{}, "id = ?", u.ID).Error
		}
		sbURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
		serviceKey := os.Getenv("SUPABASE_SERVICE_ROLE_KEY")
		if sbURL != "" && serviceKey != "" {
			req, _ := http.NewRequestWithContext(c.Request.Context(), http.MethodDelete, sbURL+"/auth/v1/admin/users/"+u.ID, nil)
			req.Header.Set("Authorization", "Bearer "+serviceKey)
			req.Header.Set("apikey", serviceKey)
			if resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req); err == nil {
				resp.Body.Close()
			}
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func AuthSendMagicLink(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Email      string `json:"email" binding:"required"`
			RedirectTo string `json:"redirectTo"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		if gdb != nil {
			_ = gdb.Create(&models.EmailLog{
				ID:        uuid.NewString(),
				To:        body.Email,
				Subject:   "Magic Link Sign-In",
				Category:  "magic_link",
				Status:    "queued",
				CreatedAt: time.Now(),
			}).Error
		}
		c.JSON(http.StatusOK, gin.H{"handled": false})
	}
}

func AuthSendVerification(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Email string `json:"email" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		if gdb != nil {
			_ = gdb.Create(&models.EmailLog{
				ID:        uuid.NewString(),
				To:        body.Email,
				Subject:   "Account Verification",
				Category:  "auth_verification",
				Status:    "queued",
				CreatedAt: time.Now(),
			}).Error
		}
		c.JSON(http.StatusOK, gin.H{"handled": false})
	}
}
