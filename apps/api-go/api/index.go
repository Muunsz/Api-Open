package handler

import (
	"log"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/muunsz/api-open/api-go/internal/db"
	"github.com/muunsz/api-open/api-go/internal/router"
	"gorm.io/gorm"
)

var (
	once   sync.Once
	engine *gin.Engine
)

func initEngine() *gin.Engine {
	once.Do(func() {
		gin.SetMode(gin.ReleaseMode)
		var gdb *gorm.DB
		if conn, err := db.Connect(); err != nil {
			log.Printf("[api-go-vercel] starting without DB (%v)", err)
		} else {
			gdb = conn
			log.Printf("[api-go-vercel] connected to PostgreSQL via GORM")
		}
		engine = router.SetupRouter(gdb)
	})
	return engine
}

// Handler is the Vercel Serverless Function entrypoint for apps/api-go.
func Handler(w http.ResponseWriter, r *http.Request) {
	initEngine().ServeHTTP(w, r)
}
