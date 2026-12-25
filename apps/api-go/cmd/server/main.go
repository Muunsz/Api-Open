package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/db"
	"github.com/muunsz/api-open/api-go/internal/handlers"
	"github.com/muunsz/api-open/api-go/internal/middleware"
	"gorm.io/gorm"
)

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

func main() {
	var gdb *gorm.DB
	if conn, err := db.Connect(); err != nil {
		log.Printf("[api-go] starting without DB (%v)", err)
	} else {
		gdb = conn
		log.Printf("[api-go] connected to PostgreSQL via GORM")
	}

	r := gin.Default()
	r.Use(corsMiddleware())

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
		api.POST("/proxy/db-query", handlers.ProxyDbQuery())
		api.Any("/proxy/webhook/:binId", handlers.WebhookCapture())
		api.GET("/proxy/webhook/:binId/events", handlers.WebhookListEvents())
		api.DELETE("/proxy/webhook/:binId/events", handlers.WebhookClearEvents())
		api.GET("/proxy/record/:sessionId", handlers.RecorderList())
		api.DELETE("/proxy/record/:sessionId", handlers.RecorderClear())
		api.GET("/proxy/record/:sessionId/events", handlers.RecorderList())
		api.DELETE("/proxy/record/:sessionId/events", handlers.RecorderClear())
		api.Any("/proxy/record/:sessionId", handlers.RecorderForward())
		api.Any("/proxy/record/:sessionId/*path", handlers.RecorderForward())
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
			authed.DELETE("/collections/:id", handlers.DeleteCollection(gdb))
			authed.GET("/collections/:id/snapshots", handlers.ListCollectionSnapshots(gdb))
			authed.POST("/collections/:id/snapshots", handlers.CreateCollectionSnapshot(gdb))
			authed.POST("/snapshots/:snapshotId/restore", handlers.RestoreCollectionSnapshot(gdb))
			authed.POST("/collections/:id/snapshots/:snapshotId/restore", handlers.RestoreCollectionSnapshot(gdb))
			authed.DELETE("/collections/:id/snapshots/:snapshotId", handlers.DeleteCollectionSnapshot(gdb))

			// Requests & Comments
			authed.POST("/collections/:collectionId/requests", handlers.CreateRequest(gdb))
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

	port := os.Getenv("PORT")
	if port == "" {
		port = "3001"
	}

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: r,
	}

	go func() {
		log.Printf("[api-go] listening on http://localhost:%s/api", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
