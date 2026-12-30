package router

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/handlers"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"gorm.io/gorm"
)

type proxyRateBucket struct {
	count   int
	resetAt time.Time
}

func proxyRateLimitMiddleware(maxPerMinute int) gin.HandlerFunc {
	var mu sync.Mutex
	buckets := map[string]proxyRateBucket{}
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if !strings.HasPrefix(path, "/api/proxy/") || strings.HasPrefix(path, "/api/proxy/webhook/") {
			c.Next()
			return
		}
		ip := c.ClientIP()
		now := time.Now()
		mu.Lock()
		b := buckets[ip]
		if now.After(b.resetAt) {
			b = proxyRateBucket{count: 0, resetAt: now.Add(time.Minute)}
		}
		b.count++
		buckets[ip] = b
		exceeded := b.count > maxPerMinute
		mu.Unlock()
		if exceeded {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"message": "Proxy rate limit exceeded. Please wait a minute and retry.",
			})
			return
		}
		c.Next()
	}
}

type gzipResponseWriter struct {
	gin.ResponseWriter
	writer io.Writer
}

func (g *gzipResponseWriter) Write(data []byte) (int, error) {
	return g.writer.Write(data)
}

func (g *gzipResponseWriter) WriteString(s string) (int, error) {
	return g.writer.Write([]byte(s))
}

func gzipMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") ||
			strings.Contains(strings.ToLower(c.GetHeader("Upgrade")), "websocket") ||
			strings.HasPrefix(c.Request.URL.Path, "/api/proxy/") {
			c.Next()
			return
		}
		gz, err := gzip.NewWriterLevel(c.Writer, gzip.BestSpeed)
		if err != nil {
			c.Next()
			return
		}
		defer gz.Close()
		c.Header("Content-Encoding", "gzip")
		c.Header("Vary", "Accept-Encoding")
		c.Writer = &gzipResponseWriter{ResponseWriter: c.Writer, writer: gz}
		c.Next()
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			c.Header("Access-Control-Allow-Origin", origin)
		} else {
			c.Header("Access-Control-Allow-Origin", "*")
		}
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, X-Admin-Token")
		c.Header("Access-Control-Allow-Methods", "GET, HEAD, PUT, PATCH, POST, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// SetupRouter builds the Gin engine with all public, authenticated, and admin routes.
func SetupRouter(gdb *gorm.DB) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), corsMiddleware(), gzipMiddleware(), proxyRateLimitMiddleware(120))

	api := r.Group("/api")
	{
		// Public health, docs, mail-log, proxy, mock, webhook & recorder
		api.GET("/health", handlers.Health(gdb))
		api.GET("/public/docs/:collectionId", handlers.GetPublicCollectionDocs(gdb))
		api.POST("/mail/auth-log", handlers.MailAuthLog(gdb))
		api.POST("/proxy/execute", handlers.ProxyExecute())
		api.GET("/proxy/image", handlers.ProxyImage())
		api.GET("/proxy/fetch-spec", handlers.ProxyFetchSpec())
		api.POST("/proxy/fetch-spec", handlers.ProxyFetchSpec())
		api.POST("/proxy/git-import", handlers.ProxyGitImport())
		api.POST("/proxy/grpc", handlers.ProxyGrpc())
		api.POST("/proxy/grpc-reflect", handlers.ProxyGrpcReflect())
		api.POST("/proxy/mcp", handlers.McpProxy())
		api.GET("/proxy/grpc-mock/:workspaceId", handlers.GrpcMockList(gdb))
		api.POST("/proxy/grpc-mock/:workspaceId", handlers.GrpcMockSave(gdb))
		api.POST("/proxy/grpc-mock/:workspaceId/invoke", handlers.GrpcMockInvoke(gdb))
		api.POST("/proxy/db-query", handlers.ProxyDbQuery())
		api.Any("/proxy/webhook/:binId", handlers.WebhookCapture())
		api.GET("/proxy/webhook/:binId/events", handlers.WebhookListEvents())
		api.DELETE("/proxy/webhook/:binId/events", handlers.WebhookClearEvents())
		api.Any("/proxy/record/:sessionId", func(c *gin.Context) {
			if c.Query("target") != "" || c.GetHeader("x-target-url") != "" {
				handlers.RecorderForward()(c)
				return
			}
			switch c.Request.Method {
			case http.MethodGet:
				handlers.RecorderList()(c)
			case http.MethodDelete:
				handlers.RecorderClear()(c)
			default:
				handlers.RecorderForward()(c)
			}
		})
		api.Any("/proxy/record/:sessionId/*path", func(c *gin.Context) {
			if c.Param("path") == "/events" && c.Query("target") == "" && c.GetHeader("x-target-url") == "" {
				switch c.Request.Method {
				case http.MethodGet:
					handlers.RecorderList()(c)
					return
				case http.MethodDelete:
					handlers.RecorderClear()(c)
					return
				}
			}
			handlers.RecorderForward()(c)
		})
		api.Any("/mock/:collectionId", handlers.MockHandler(gdb))
		api.Any("/mock/:collectionId/*path", handlers.MockHandler(gdb))

		// Authenticated Workspace & Resource routes (Supabase Bearer JWT)
		authed := api.Group("", middleware.RequireSupabaseAuth(gdb))
		{
			// Auth account actions
			authed.POST("/auth/reset-password", handlers.AuthResetPassword(gdb))
			authed.DELETE("/auth/account", handlers.AuthDeleteAccount(gdb))
			authed.POST("/auth/magic-link", handlers.AuthSendMagicLink(gdb))
			authed.POST("/auth/send-magic-link", handlers.AuthSendMagicLink(gdb))
			authed.POST("/auth/send-verification", handlers.AuthSendVerification(gdb))

			// Workspaces, Team Members, Invitations, Profile & Logs
			authed.GET("/workspaces", handlers.ListWorkspaces(gdb))
			authed.POST("/workspaces", handlers.CreateWorkspace(gdb))
			authed.PATCH("/workspaces/:workspaceId", handlers.UpdateWorkspace(gdb))
			authed.DELETE("/workspaces/:workspaceId", handlers.DeleteWorkspace(gdb))
			authed.GET("/workspaces/profile/me", handlers.GetProfileMe(gdb))
			authed.PATCH("/workspaces/profile/me", handlers.UpdateProfileMe(gdb))
			authed.GET("/workspaces/logs", handlers.ListActivityLogs(gdb))
			authed.POST("/workspaces/logs", handlers.CreateActivityLog(gdb))
			authed.DELETE("/workspaces/logs", handlers.ClearActivityLogs(gdb))
			authed.GET("/workspaces/email-logs", handlers.ListEmailLogs(gdb))
			authed.GET("/workspaces/invitations/pending", handlers.ListPendingInvitations(gdb))
			authed.POST("/workspaces/invitations/:id/accept", handlers.AcceptInvitation(gdb))
			authed.POST("/workspaces/invitations/:id/decline", handlers.DeclineInvitation(gdb))
			authed.GET("/workspaces/:workspaceId/members", handlers.ListWorkspaceMembers(gdb))
			authed.POST("/workspaces/:workspaceId/invite", handlers.InviteWorkspaceMember(gdb))
			authed.POST("/workspaces/:workspaceId/invitations", handlers.InviteWorkspaceMember(gdb))
			authed.PATCH("/workspaces/:workspaceId/members/:memberId", handlers.UpdateMemberRole(gdb))
			authed.DELETE("/workspaces/:workspaceId/members/:memberId", handlers.RemoveMember(gdb))

			// Collections & Snapshots
			authed.GET("/workspaces/:workspaceId/collections", handlers.ListWorkspaceCollections(gdb))
			authed.POST("/workspaces/:workspaceId/collections", handlers.CreateCollection(gdb))
			authed.PATCH("/collections/:id", handlers.UpdateCollection(gdb))
			authed.POST("/collections/:id/duplicate", handlers.DuplicateCollection(gdb))
			authed.POST("/collections/:id/fork", handlers.ForkCollection(gdb))
			authed.DELETE("/collections/:id", handlers.DeleteCollection(gdb))
			authed.GET("/collections/:id/snapshots", handlers.ListCollectionSnapshots(gdb))
			authed.POST("/collections/:id/snapshots", handlers.CreateCollectionSnapshot(gdb))
			authed.POST("/snapshots/:snapshotId/restore", handlers.RestoreCollectionSnapshot(gdb))
			authed.POST("/collections/:id/snapshots/:snapshotId/restore", handlers.RestoreCollectionSnapshot(gdb))
			authed.DELETE("/collections/:id/snapshots/:snapshotId", handlers.DeleteCollectionSnapshot(gdb))

			// Requests & Comments
			authed.POST("/collections/:id/requests", handlers.CreateRequest(gdb))
			authed.POST("/collections/:id/requests/bulk", handlers.CreateRequestsBulk(gdb))
			authed.PATCH("/requests/:id", handlers.UpdateRequest(gdb))
			authed.DELETE("/requests/:id", handlers.DeleteRequest(gdb))
			authed.GET("/requests/:id/comments", handlers.ListRequestComments(gdb))
			authed.POST("/requests/:id/comments", handlers.CreateRequestComment(gdb))
			authed.DELETE("/comments/:commentId", handlers.DeleteComment(gdb))

			// Environments
			authed.GET("/workspaces/:workspaceId/environments", handlers.ListEnvironments(gdb))
			authed.POST("/workspaces/:workspaceId/environments", handlers.CreateEnvironment(gdb))
			authed.PATCH("/environments/:id", handlers.UpdateEnvironment(gdb))
			authed.DELETE("/environments/:id", handlers.DeleteEnvironment(gdb))

			// Request History
			authed.GET("/workspaces/:workspaceId/history", handlers.ListHistory(gdb))
			authed.POST("/workspaces/:workspaceId/history", handlers.CreateHistory(gdb))
			authed.DELETE("/workspaces/:workspaceId/history", handlers.ClearHistory(gdb))

			// Monitors
			authed.GET("/workspaces/:workspaceId/monitors", handlers.ListMonitors(gdb))
			authed.POST("/workspaces/:workspaceId/monitors", handlers.CreateMonitor(gdb))
			authed.PATCH("/monitors/:id", handlers.UpdateMonitor(gdb))
			authed.POST("/monitors/:id/run", handlers.RunMonitor(gdb))
			authed.PATCH("/monitors/:id/toggle", handlers.ToggleMonitor(gdb))
			authed.DELETE("/monitors/:id", handlers.DeleteMonitor(gdb))

			// Service Accounts & Team API Keys
			authed.GET("/workspaces/:workspaceId/api-keys", handlers.ListWorkspaceApiKeys(gdb))
			authed.POST("/workspaces/:workspaceId/api-keys", handlers.CreateWorkspaceApiKey(gdb))
			authed.DELETE("/api-keys/:id", handlers.DeleteWorkspaceApiKey(gdb))

			// Collection Pull Requests
			authed.GET("/workspaces/:workspaceId/pull-requests", handlers.ListWorkspacePullRequests(gdb))
			authed.POST("/workspaces/:workspaceId/pull-requests", handlers.CreatePullRequest(gdb))
			authed.POST("/pull-requests/:id/merge", handlers.MergePullRequest(gdb))
			authed.POST("/pull-requests/:id/close", handlers.ClosePullRequest(gdb))
		}

		// Admin Panel routes
		api.POST("/admin/login", handlers.AdminLogin())
		admin := api.Group("/admin", middleware.RequireAdminAuth())
		{
			admin.GET("/me", handlers.AdminMe())
			admin.GET("/overview", handlers.AdminOverview(gdb))
			admin.GET("/users", handlers.AdminListUsers(gdb))
			admin.POST("/users/:id/verify-email", handlers.AdminVerifyUserEmail(gdb))
			admin.POST("/users/:id/reset-password", handlers.AdminResetUserPassword(gdb))
			admin.DELETE("/users/:id", handlers.AdminDeleteUser(gdb))
			admin.GET("/workspaces", handlers.AdminListWorkspaces(gdb))
			admin.PATCH("/workspaces/:id/type", handlers.AdminToggleWorkspaceType(gdb))
			admin.PATCH("/workspaces/:id/toggle-type", handlers.AdminToggleWorkspaceType(gdb))
			admin.DELETE("/workspaces/:id", handlers.AdminDeleteWorkspace(gdb))
			admin.GET("/collections", handlers.AdminListCollections(gdb))
			admin.DELETE("/collections/:id", handlers.AdminDeleteCollection(gdb))
			admin.GET("/requests", handlers.AdminListRequests(gdb))
			admin.DELETE("/requests/:id", handlers.AdminDeleteRequest(gdb))
			admin.GET("/snapshots", handlers.AdminListSnapshots(gdb))
			admin.DELETE("/snapshots/:id", handlers.AdminDeleteSnapshot(gdb))
			admin.GET("/histories", handlers.AdminListHistories(gdb))
			admin.DELETE("/histories/purge", handlers.AdminPurgeHistories(gdb))
			admin.GET("/activities", handlers.AdminListActivities(gdb))
			admin.DELETE("/activities/purge", handlers.AdminPurgeActivities(gdb))
			admin.GET("/emails", handlers.AdminListEmails(gdb))
			admin.POST("/emails/test", handlers.AdminSendTestEmail(gdb))
			admin.DELETE("/emails/purge", handlers.AdminPurgeEmails(gdb))
			admin.GET("/monitors", handlers.AdminListMonitors(gdb))
			admin.PATCH("/monitors/:id/toggle", handlers.AdminToggleMonitor(gdb))
			admin.DELETE("/monitors/:id", handlers.AdminDeleteMonitor(gdb))
			admin.GET("/environments", handlers.AdminListEnvironments(gdb))
			admin.DELETE("/environments/:id", handlers.AdminDeleteEnvironment(gdb))
			admin.GET("/comments", handlers.AdminListComments(gdb))
			admin.DELETE("/comments/:id", handlers.AdminDeleteComment(gdb))
		}
	}

	return r
}
