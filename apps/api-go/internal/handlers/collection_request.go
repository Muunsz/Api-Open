package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"github.com/muunsz/api-open/api-go/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func toJSONOrDefault(raw json.RawMessage, fallback string) datatypes.JSON {
	if len(raw) == 0 {
		return datatypes.JSON(fallback)
	}
	return datatypes.JSON(raw)
}

func ListWorkspaceCollections(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		if wsID == "" {
			wsID = c.Query("workspaceId")
		}
		q := gdb.Preload("Requests", func(db *gorm.DB) *gorm.DB {
			return db.Order(`"order" asc, "createdAt" asc`)
		}).Order(`"order" asc, "createdAt" asc`)
		if wsID != "" {
			q = q.Where(`"workspaceId" = ?`, wsID)
		}
		var cols []models.Collection
		if err := q.Find(&cols).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, cols)
	}
}

func CreateCollection(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID := c.Param("workspaceId")
		var body struct {
			Name      string          `json:"name" binding:"required"`
			ParentID  *string         `json:"parentId"`
			Auth      json.RawMessage `json:"auth"`
			Headers   json.RawMessage `json:"headers"`
			Variables json.RawMessage `json:"variables"`
			Order     int             `json:"order"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		col := models.Collection{
			ID:          uuid.NewString(),
			WorkspaceID: wsID,
			ParentID:    body.ParentID,
			Name:        strings.TrimSpace(body.Name),
			Auth:        toJSONOrDefault(body.Auth, `{"type":"none"}`),
			Headers:     toJSONOrDefault(body.Headers, `[]`),
			Variables:   toJSONOrDefault(body.Variables, `[]`),
			Order:       body.Order,
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		}
		if err := gdb.Create(&col).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, col)
	}
}

func UpdateCollection(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		updates := map[string]any{"updatedAt": time.Now()}
		for _, k := range []string{"name", "parentId", "order"} {
			if v, ok := body[k]; ok {
				updates[k] = v
			}
		}
		for _, k := range []string{"auth", "headers", "variables"} {
			if v, ok := body[k]; ok {
				if b, err := json.Marshal(v); err == nil {
					updates[k] = datatypes.JSON(b)
				}
			}
		}
		if err := gdb.Model(&models.Collection{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		var col models.Collection
		_ = gdb.Preload("Requests").Where("id = ?", id).First(&col).Error
		c.JSON(http.StatusOK, col)
	}
}

func DeleteCollection(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		if err := gdb.Delete(&models.Collection{}, "id = ?", id).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func ListCollectionSnapshots(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		colID := c.Param("id")
		var snaps []models.CollectionSnapshot
		if err := gdb.Where(`"collectionId" = ?`, colID).Order(`"createdAt" desc`).Find(&snaps).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, snaps)
	}
}

func CreateCollectionSnapshot(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		colID := c.Param("id")
		var body struct {
			Version string  `json:"version" binding:"required"`
			Note    *string `json:"note"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		var col models.Collection
		if err := gdb.Preload("Requests").Where("id = ?", colID).First(&col).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Collection not found"})
			return
		}
		payloadBytes, _ := json.Marshal(col)
		snap := models.CollectionSnapshot{
			ID:           uuid.NewString(),
			CollectionID: colID,
			Version:      strings.TrimSpace(body.Version),
			Note:         body.Note,
			Data:         datatypes.JSON(payloadBytes),
			CreatedAt:    time.Now(),
		}
		if err := gdb.Create(&snap).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, snap)
	}
}

func DeleteCollectionSnapshot(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		snapID := c.Param("snapshotId")
		_ = gdb.Delete(&models.CollectionSnapshot{}, "id = ?", snapID).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func RestoreCollectionSnapshot(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		colID := c.Param("id")
		snapID := c.Param("snapshotId")
		var snap models.CollectionSnapshot
		q := gdb.Where("id = ?", snapID)
		if colID != "" {
			q = q.Where(`"collectionId" = ?`, colID)
		}
		if err := q.First(&snap).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Snapshot not found"})
			return
		}
		if colID == "" {
			colID = snap.CollectionID
		}
		var payload struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Requests    []struct {
				Name             string          `json:"name"`
				Method           string          `json:"method"`
				URL              string          `json:"url"`
				Headers          json.RawMessage `json:"headers"`
				QueryParams      json.RawMessage `json:"queryParams"`
				PathParams       json.RawMessage `json:"pathParams"`
				Auth             json.RawMessage `json:"auth"`
				Body             json.RawMessage `json:"body"`
				Examples         json.RawMessage `json:"examples"`
				Settings         json.RawMessage `json:"settings"`
				PreRequestScript *string         `json:"preRequestScript"`
				TestScript       *string         `json:"testScript"`
				Order            int             `json:"order"`
			} `json:"requests"`
		}
		if err := json.Unmarshal(snap.Data, &payload); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid snapshot payload"})
			return
		}
		err := gdb.Transaction(func(tx *gorm.DB) error {
			if payload.Name != "" {
				_ = tx.Model(&models.Collection{}).Where("id = ?", colID).Updates(map[string]any{
					"name":        payload.Name,
					"description": payload.Description,
					"updatedAt":   time.Now(),
				}).Error
			}
			if err := tx.Delete(&models.ApiRequest{}, `"collectionId" = ?`, colID).Error; err != nil {
				return err
			}
			for idx, r := range payload.Requests {
				method := strings.ToUpper(strings.TrimSpace(r.Method))
				if method == "" {
					method = "GET"
				}
				name := strings.TrimSpace(r.Name)
				if name == "" {
					name = "Request"
				}
				order := r.Order
				if order == 0 {
					order = idx
				}
				req := models.ApiRequest{
					ID:               uuid.NewString(),
					CollectionID:     colID,
					Name:             name,
					Method:           method,
					URL:              r.URL,
					Headers:          toJSONOrDefault(r.Headers, `[]`),
					QueryParams:      toJSONOrDefault(r.QueryParams, `[]`),
					PathParams:       toJSONOrDefault(r.PathParams, `[]`),
					Auth:             toJSONOrDefault(r.Auth, `{"type":"none"}`),
					Body:             toJSONOrDefault(r.Body, `{"mode":"none"}`),
					Examples:         toJSONOrDefault(r.Examples, `[]`),
					Settings:         toJSONOrDefault(r.Settings, `{}`),
					PreRequestScript: r.PreRequestScript,
					TestScript:       r.TestScript,
					Order:            order,
					CreatedAt:        time.Now(),
					UpdatedAt:        time.Now(),
				}
				if err := tx.Create(&req).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		var col models.Collection
		_ = gdb.Preload("Requests", func(db *gorm.DB) *gorm.DB {
			return db.Order(`"order" asc`)
		}).Where("id = ?", colID).First(&col).Error
		c.JSON(http.StatusOK, gin.H{"ok": true, "collection": col})
	}
}

func CreateRequest(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		colID := c.Param("id")
		if colID == "" {
			colID = c.Param("collectionId")
		}
		var body struct {
			Name             string          `json:"name"`
			Method           string          `json:"method"`
			URL              string          `json:"url"`
			Headers          json.RawMessage `json:"headers"`
			QueryParams      json.RawMessage `json:"queryParams"`
			PathParams       json.RawMessage `json:"pathParams"`
			Auth             json.RawMessage `json:"auth"`
			Body             json.RawMessage `json:"body"`
			Examples         json.RawMessage `json:"examples"`
			Settings         json.RawMessage `json:"settings"`
			PreRequestScript *string         `json:"preRequestScript"`
			TestScript       *string         `json:"testScript"`
			Order            int             `json:"order"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		method := strings.ToUpper(strings.TrimSpace(body.Method))
		if method == "" {
			method = "GET"
		}
		name := strings.TrimSpace(body.Name)
		if name == "" {
			name = "New Request"
		}
		req := models.ApiRequest{
			ID:               uuid.NewString(),
			CollectionID:     colID,
			Name:             name,
			Method:           method,
			URL:              body.URL,
			Headers:          toJSONOrDefault(body.Headers, `[]`),
			QueryParams:      toJSONOrDefault(body.QueryParams, `[]`),
			PathParams:       toJSONOrDefault(body.PathParams, `[]`),
			Auth:             toJSONOrDefault(body.Auth, `{"type":"none"}`),
			Body:             toJSONOrDefault(body.Body, `{"mode":"none"}`),
			Examples:         toJSONOrDefault(body.Examples, `[]`),
			Settings:         toJSONOrDefault(body.Settings, `{}`),
			PreRequestScript: body.PreRequestScript,
			TestScript:       body.TestScript,
			Order:            body.Order,
			CreatedAt:        time.Now(),
			UpdatedAt:        time.Now(),
		}
		if err := gdb.Create(&req).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, req)
	}
}

func CreateRequestsBulk(gdb *gorm.DB) gin.HandlerFunc {
	type reqInput struct {
		Name             string          `json:"name"`
		Method           string          `json:"method"`
		URL              string          `json:"url"`
		Headers          json.RawMessage `json:"headers"`
		QueryParams      json.RawMessage `json:"queryParams"`
		PathParams       json.RawMessage `json:"pathParams"`
		Auth             json.RawMessage `json:"auth"`
		Body             json.RawMessage `json:"body"`
		Examples         json.RawMessage `json:"examples"`
		Settings         json.RawMessage `json:"settings"`
		PreRequestScript *string         `json:"preRequestScript"`
		TestScript       *string         `json:"testScript"`
		Order            int             `json:"order"`
	}
	return func(c *gin.Context) {
		colID := c.Param("id")
		if colID == "" {
			colID = c.Param("collectionId")
		}
		var body struct {
			Requests []reqInput `json:"requests" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		if len(body.Requests) == 0 {
			c.JSON(http.StatusOK, []models.ApiRequest{})
			return
		}
		now := time.Now()
		reqs := make([]models.ApiRequest, 0, len(body.Requests))
		for idx, item := range body.Requests {
			method := strings.ToUpper(strings.TrimSpace(item.Method))
			if method == "" {
				method = "GET"
			}
			name := strings.TrimSpace(item.Name)
			if name == "" {
				name = "New Request"
			}
			order := item.Order
			if order == 0 {
				order = idx
			}
			reqs = append(reqs, models.ApiRequest{
				ID:               uuid.NewString(),
				CollectionID:     colID,
				Name:             name,
				Method:           method,
				URL:              item.URL,
				Headers:          toJSONOrDefault(item.Headers, `[]`),
				QueryParams:      toJSONOrDefault(item.QueryParams, `[]`),
				PathParams:       toJSONOrDefault(item.PathParams, `[]`),
				Auth:             toJSONOrDefault(item.Auth, `{"type":"none"}`),
				Body:             toJSONOrDefault(item.Body, `{"mode":"none"}`),
				Examples:         toJSONOrDefault(item.Examples, `[]`),
				Settings:         toJSONOrDefault(item.Settings, `{}`),
				PreRequestScript: item.PreRequestScript,
				TestScript:       item.TestScript,
				Order:            order,
				CreatedAt:        now,
				UpdatedAt:        now,
			})
		}
		if err := gdb.CreateInBatches(&reqs, 100).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, reqs)
	}
}

func UpdateRequest(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		updates := map[string]any{"updatedAt": time.Now()}
		for _, k := range []string{"name", "method", "url", "collectionId", "preRequestScript", "testScript", "order"} {
			if v, ok := body[k]; ok {
				updates[k] = v
			}
		}
		for _, k := range []string{"headers", "queryParams", "pathParams", "auth", "body", "examples", "settings"} {
			if v, ok := body[k]; ok {
				if b, err := json.Marshal(v); err == nil {
					updates[k] = datatypes.JSON(b)
				}
			}
		}
		if err := gdb.Model(&models.ApiRequest{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		var req models.ApiRequest
		_ = gdb.Where("id = ?", id).First(&req).Error
		c.JSON(http.StatusOK, req)
	}
}

func DeleteRequest(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		_ = gdb.Delete(&models.ApiRequest{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func ListRequestComments(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := c.Param("id")
		var list []models.RequestComment
		if err := gdb.Preload("User").Where(`"requestId" = ?`, reqID).Order(`"createdAt" desc`).Find(&list).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateRequestComment(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := middleware.GetAuthUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			return
		}
		reqID := c.Param("id")
		var body struct {
			Content string `json:"content" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		comment := models.RequestComment{
			ID:        uuid.NewString(),
			RequestID: reqID,
			UserID:    u.ID,
			Content:   strings.TrimSpace(body.Content),
			CreatedAt: time.Now(),
		}
		if err := gdb.Create(&comment).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
		_ = gdb.Preload("User").Where("id = ?", comment.ID).First(&comment).Error
		c.JSON(http.StatusCreated, comment)
	}
}

func DeleteComment(gdb *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("commentId")
		_ = gdb.Delete(&models.RequestComment{}, "id = ?", id).Error
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
