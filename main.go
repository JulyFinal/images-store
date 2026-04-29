package main

import (
	"img-store/config"
	"img-store/handlers"
	"img-store/storage"
	"log"
	"runtime/debug"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()

	// 设置内存限制
	debug.SetMemoryLimit(cfg.MaxMemoryMB * 1024 * 1024)

	// 初始化存储
	store, err := storage.NewStorage(cfg.DBPath)
	if err != nil {
		log.Fatalf("Failed to initialize storage: %v", err)
	}
	defer store.Close()

	// 初始化处理器
	srv := handlers.NewServer(store)

	// 配置 Gin
	r := gin.Default()
	
	// 路由
	r.POST("/upload", srv.Upload)
	r.POST("/upload/batch", srv.UploadBatch)
	r.GET("/image/:name", srv.GetImage)
	r.POST("/delete", srv.Delete)

	log.Printf("Starting image store server on :%s (DB: %s)", cfg.Port, cfg.DBPath)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
