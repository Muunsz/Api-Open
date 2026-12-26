package handlers

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/gorm"
)

var prMigrateOnce sync.Once

func ensurePRTable(gdb *gorm.DB) {
	if gdb == nil {
		return
	}
	prMigrateOnce.Do(func() {
		_ = gdb.AutoMigrate(&models.CollectionPullRequest{})
	})
}

// ForkCollection clones a collection and all of its requests as a fork in the workspace.
func ForkCollection(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		colID := c.Param("id")
		var body struct {
			Name string `json:"name"`
		}
		_ = c.ShouldBindJSON(&body)

		var src models.Collection
		if err := gdb.Where("id = ?", colID).First(&src).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Source collection not found"})
			return
		}

		forkName := strings.TrimSpace(body.Name)
		if forkName == "" {
			forkName = src.Name + " (Fork)"
		}
		now := time.Now().UTC()
		fork := models.Collection{
			ID:          uuid.NewString(),
			Name:        forkName,
			WorkspaceID: src.WorkspaceID,
			ParentID:    src.ParentID,
			Auth:        src.Auth,
			Headers:     src.Headers,
			Variables:   src.Variables,
			Order:       src.Order,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := gdb.Create(&fork).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}

		var srcReqs []models.ApiRequest
		_ = gdb.Where(`"collectionId" = ?`, src.ID).Find(&srcReqs).Error
		for _, r := range srcReqs {
			copyReq := r
			copyReq.ID = uuid.NewString()
			copyReq.CollectionID = fork.ID
			copyReq.CreatedAt = now
			copyReq.UpdatedAt = now
			_ = gdb.Create(&copyReq).Error
		}

		// Optionally create a draft/open PR record if requested
		_ = u
		c.JSON(http.StatusCreated, fork)
	}
}

func ListWorkspacePullRequests(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ensurePRTable(gdb)
		wsID := c.Param("workspaceId")
		var list []models.CollectionPullRequest
		if err := gdb.Where(`"workspaceId" = ?`, wsID).Order(`"createdAt" desc`).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreatePullRequest(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ensurePRTable(gdb)
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		wsID := c.Param("workspaceId")
		var body struct {
			SourceCollectionID string  `json:"sourceCollectionId" binding:"required"`
			TargetCollectionID string  `json:"targetCollectionId" binding:"required"`
			Title              string  `json:"title" binding:"required"`
			Description        *string `json:"description"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		now := time.Now().UTC()
		pr := models.CollectionPullRequest{
			ID:                 uuid.NewString(),
			WorkspaceID:        wsID,
			SourceCollectionID: body.SourceCollectionID,
			TargetCollectionID: body.TargetCollectionID,
			Title:              strings.TrimSpace(body.Title),
			Description:        body.Description,
			Status:             "OPEN",
			AuthorID:           u.ID,
			AuthorEmail:        u.Email,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if err := gdb.Create(&pr).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, pr)
	}
}

// MergePullRequest syncs requests from SourceCollectionID into TargetCollectionID (upsert by method+url).
func MergePullRequest(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ensurePRTable(gdb)
		id := c.Param("id")
		var pr models.CollectionPullRequest
		if err := gdb.Where("id = ?", id).First(&pr).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Pull request not found"})
			return
		}
		if pr.Status != "OPEN" {
			c.JSON(http.StatusBadRequest, gin.H{"message": "Pull request is already " + pr.Status})
			return
		}

		var srcReqs []models.ApiRequest
		var dstReqs []models.ApiRequest
		_ = gdb.Where(`"collectionId" = ?`, pr.SourceCollectionID).Find(&srcReqs).Error
		_ = gdb.Where(`"collectionId" = ?`, pr.TargetCollectionID).Find(&dstReqs).Error

		dstByKey := map[string]models.ApiRequest{}
		for _, r := range dstReqs {
			dstByKey[strings.ToUpper(r.Method)+" "+strings.TrimSpace(r.URL)] = r
		}

		now := time.Now().UTC()
		mergedCount := 0
		for _, s := range srcReqs {
			key := strings.ToUpper(s.Method) + " " + strings.TrimSpace(s.URL)
			if existing, exists := dstByKey[key]; exists {
				_ = gdb.Model(&existing).Updates(map[string]any{
					"name":             s.Name,
					"headers":          s.Headers,
					"queryParams":      s.QueryParams,
					"pathParams":       s.PathParams,
					"body":             s.Body,
					"auth":             s.Auth,
					"examples":         s.Examples,
					"settings":         s.Settings,
					"preRequestScript": s.PreRequestScript,
					"testScript":       s.TestScript,
					"updatedAt":        now,
				}).Error
			} else {
				newReq := s
				newReq.ID = uuid.NewString()
				newReq.CollectionID = pr.TargetCollectionID
				newReq.CreatedAt = now
				newReq.UpdatedAt = now
				_ = gdb.Create(&newReq).Error
			}
			mergedCount++
		}

		_ = gdb.Model(&pr).Updates(map[string]any{
			"status":    "MERGED",
			"mergedAt":  now,
			"updatedAt": now,
		}).Error
		pr.Status = "MERGED"
		pr.MergedAt = &now
		c.JSON(http.StatusOK, gin.H{"pullRequest": pr, "mergedRequests": mergedCount})
	}
}

func ClosePullRequest(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ensurePRTable(gdb)
		id := c.Param("id")
		now := time.Now().UTC()
		if err := gdb.Model(&models.CollectionPullRequest{}).
			Where("id = ?", id).
			Updates(map[string]any{"status": "CLOSED", "updatedAt": now}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
