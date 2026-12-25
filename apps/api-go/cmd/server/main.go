package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/muunsz/api-open/api-go/internal/db"
	"github.com/muunsz/api-open/api-go/internal/router"
	"gorm.io/gorm"
)

func main() {
	var gdb *gorm.DB
	if conn, err := db.Connect(); err != nil {
		log.Printf("[api-go] starting without DB (%v)", err)
	} else {
		gdb = conn
		log.Printf("[api-go] connected to PostgreSQL via GORM")
	}

	r := router.SetupRouter(gdb)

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
