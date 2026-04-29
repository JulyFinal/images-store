# img_store Advanced Configuration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Enhance the image storage service with TTL management (asynchronous sliding expiration), memory/storage limits with LRU eviction, and comprehensive environment-based configuration, packaged for Docker deployment.

**Architecture:** 
1. **Config:** Introduce `godotenv` to load `.env` variables and provide defaults.
2. **TTL/Sliding Expiration:** An async `ttlRefreshQueue` avoids blocking GET requests while extending image life.
3. **Storage Limits:** A background goroutine periodically checks directory size and evicts oldest items using a `time:` index in BadgerDB.
4. **Memory Limits:** Utilize `debug.SetMemoryLimit` to enforce the requested RAM boundary.

**Tech Stack:** Go 1.24, Gin, BadgerDB v3, godotenv, Docker.

---

### Task 1: Configuration Management

**Files:**
- Create: `config/config.go`
- Create: `.env.example`
- Modify: `main.go`

- [ ] **Step 1: Create config structure and load logic**
Create `config/config.go`:
```go
package config

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port          string
	DBPath        string
	ImageTTL      time.Duration
	MaxMemoryMB   int64
	MaxStorageGB  int64
	AutoResetTTL  bool
}

func Load() *Config {
	_ = godotenv.Load() // Ignore error if .env doesn't exist

	cfg := &Config{
		Port:         getEnv("PORT", "8080"),
		DBPath:       getEnv("DB_PATH", "./data"),
		ImageTTL:     getEnvDuration("IMAGE_TTL", 28*24*time.Hour),
		MaxMemoryMB:  getEnvInt("MAX_MEMORY_MB", 1024),
		MaxStorageGB: getEnvInt("MAX_STORAGE_GB", 20),
		AutoResetTTL: getEnvBool("AUTO_RESET_TTL", true),
	}

	// Ensure DB directory exists
	if err := os.MkdirAll(cfg.DBPath, 0755); err != nil {
		log.Fatalf("Failed to create DB_PATH: %v", err)
	}

	return cfg
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int64) int64 {
	str := getEnv(key, "")
	if str == "" {
		return fallback
	}
	val, err := strconv.ParseInt(str, 10, 64)
	if err != nil {
		return fallback
	}
	return val
}

func getEnvBool(key string, fallback bool) bool {
	str := getEnv(key, "")
	if str == "" {
		return fallback
	}
	val, err := strconv.ParseBool(str)
	if err != nil {
		return fallback
	}
	return val
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	str := getEnv(key, "")
	if str == "" {
		return fallback
	}
	val, err := time.ParseDuration(str)
	if err != nil {
		return fallback
	}
	return val
}
```

- [ ] **Step 2: Create .env.example**
Create `.env.example`:
```env
PORT=8080
DB_PATH=./data
IMAGE_TTL=672h
MAX_MEMORY_MB=1024
MAX_STORAGE_GB=20
AUTO_RESET_TTL=true
```

- [ ] **Step 3: Modify main.go to use config and install godotenv**
Run `go get github.com/joho/godotenv` to install the dependency.
Modify `main.go` to use config and set memory limit:
```go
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

	// Set soft memory limit to trigger GC more aggressively
	if cfg.MaxMemoryMB > 0 {
		debug.SetMemoryLimit(cfg.MaxMemoryMB * 1024 * 1024)
		log.Printf("Memory limit set to %d MB", cfg.MaxMemoryMB)
	}

	store, err := storage.NewStorage(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize storage: %v", err)
	}
	defer store.Close()

	srv := handlers.NewServer(store)
	r := gin.Default()
	r.POST("/upload", srv.Upload)
	r.POST("/upload/batch", srv.UploadBatch)
	r.GET("/image/:name", srv.GetImage)
	r.POST("/delete", srv.Delete)

	log.Printf("Starting image store server on :%s (DB: %s)", cfg.Port, cfg.DBPath)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
```

- [ ] **Step 4: Commit**
```bash
git add config/config.go .env.example main.go go.mod go.sum
git commit -m "feat: add environment configuration and memory limits"
```

### Task 2: Storage Layer Configuration and TTL

**Files:**
- Modify: `storage/storage.go`
- Modify: `handlers/handlers.go`

- [ ] **Step 1: Update Storage struct and initialization**
Modify `storage/storage.go`:
```go
package storage

import (
	"fmt"
	"img-store/config"
	"img-store/models"
	"log"
	"path/filepath"
	"time"

	"github.com/dgraph-io/badger/v3"
)

type Storage struct {
	db              *badger.DB
	queue           chan models.ImageUploadRequest
	ttlRefreshQueue chan string
	cfg             *config.Config
}

func NewStorage(cfg *config.Config) (*Storage, error) {
	opts := badger.DefaultOptions(cfg.DBPath)
	opts.Logger = nil // 减少日志噪音
	db, err := badger.Open(opts)
	if err != nil {
		return nil, err
	}
	s := &Storage{
		db:              db,
		queue:           make(chan models.ImageUploadRequest, 10000),
		ttlRefreshQueue: make(chan string, 10000),
		cfg:             cfg,
	}
	go s.worker()
	go s.ttlWorker()
	go s.storageMonitorWorker()
	return s, nil
}
```

- [ ] **Step 2: Update worker logic for TTL and Time Index**
Modify `worker` in `storage/storage.go`:
```go
func (s *Storage) worker() {
	for req := range s.queue {
		err := s.db.Update(func(txn *badger.Txn) error {
			// Write with TTL if configured
			entry := badger.NewEntry([]byte("img:"+req.Name), []byte(req.Base64))
			if s.cfg.ImageTTL > 0 {
				entry.WithTTL(s.cfg.ImageTTL)
			}
			if err := txn.SetEntry(entry); err != nil {
				return err
			}

			// Write LRU time index
			now := time.Now().UnixNano()
			txn.Set([]byte(fmt.Sprintf("time:%020d:%s", now, req.Name)), []byte{1})

			if req.Project != "" {
				txn.Set([]byte("idx:"+req.Project+":"+req.Name), []byte{1})
				txn.Set([]byte("meta:"+req.Name), []byte(req.Project))
			}
			return nil
		})
		if err != nil {
			log.Printf("Worker storage error: %v", err)
		}
	}
}
```

- [ ] **Step 3: Implement Async TTL Refresh**
Add `ttlWorker` and update `GetImage` in `storage/storage.go`:
```go
func (s *Storage) ttlWorker() {
	for name := range s.ttlRefreshQueue {
		s.db.Update(func(txn *badger.Txn) error {
			item, err := txn.Get([]byte("img:" + name))
			if err != nil {
				return err
			}
			val, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			// Rewrite to extend TTL
			entry := badger.NewEntry([]byte("img:"+name), val)
			if s.cfg.ImageTTL > 0 {
				entry.WithTTL(s.cfg.ImageTTL)
			}
			// Update time index (LRU)
			now := time.Now().UnixNano()
			txn.Set([]byte(fmt.Sprintf("time:%020d:%s", now, name)), []byte{1})
			
			return txn.SetEntry(entry)
		})
	}
}

func (s *Storage) GetImage(name string) (string, error) {
	var val []byte
	err := s.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get([]byte("img:" + name))
		if err != nil {
			return err
		}
		val, err = item.ValueCopy(nil)
		return err
	})
	if err == nil && s.cfg.AutoResetTTL {
		select {
		case s.ttlRefreshQueue <- name:
		default:
			// Queue full, skip refresh
		}
	}
	return string(val), err
}

func (s *Storage) Close() {
	close(s.queue)
	close(s.ttlRefreshQueue)
	s.db.Close()
}
```

- [ ] **Step 4: Commit**
```bash
git add storage/storage.go
git commit -m "feat: implement async TTL refresh and time index"
```

### Task 3: Storage Limit Enforcement (LRU Eviction)

**Files:**
- Modify: `storage/storage.go`

- [ ] **Step 1: Implement directory size calculation**
Add to `storage/storage.go`:
```go
func dirSize(path string) (int64, error) {
	var size int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return err
	})
	return size, err
}
```

- [ ] **Step 2: Implement monitor worker**
Add to `storage/storage.go`:
```go
func (s *Storage) storageMonitorWorker() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		if s.cfg.MaxStorageGB <= 0 {
			continue
		}
		maxBytes := s.cfg.MaxStorageGB * 1024 * 1024 * 1024
		size, err := dirSize(s.cfg.DBPath)
		if err != nil {
			log.Printf("Error checking DB size: %v", err)
			continue
		}

		if size > maxBytes {
			log.Printf("Storage size %d exceeds limit %d. Starting eviction.", size, maxBytes)
			s.evictOldest(size - int64(float64(maxBytes)*0.8)) // Evict down to 80%
		}
	}
}

func (s *Storage) evictOldest(targetBytes int64) {
	var bytesEvicted int64
	
	s.db.Update(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = false
		it := txn.NewIterator(opts)
		defer it.Close()
		
		prefix := []byte("time:")
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			if bytesEvicted >= targetBytes {
				break
			}
			
			key := it.Item().Key()
			// key format: time:00000000000000000000:name
			if len(key) > 26 {
				name := string(key[26:])
				
				// Estimate size (key + val)
				item, err := txn.Get([]byte("img:" + name))
				if err == nil {
					bytesEvicted += item.EstimatedSize()
					s.deleteSingle(txn, name)
				}
				txn.Delete(key) // Remove the time index
			}
		}
		return nil
	})
	
	s.db.RunValueLogGC(0.5)
}
```

- [ ] **Step 3: Commit**
```bash
git add storage/storage.go
git commit -m "feat: implement storage limit eviction"
```

### Task 4: Dockerization

**Files:**
- Create: `Dockerfile`
- Create: `docker-compose.yml`

- [ ] **Step 1: Create Dockerfile**
Create `Dockerfile`:
```dockerfile
FROM golang:1.24-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o img-server main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /app
COPY --from=builder /app/img-server .
COPY .env.example .env

# Data volume
VOLUME /app/data

EXPOSE 8080
CMD ["./img-server"]
```

- [ ] **Step 2: Create docker-compose.yml**
Create `docker-compose.yml`:
```yaml
version: '3.8'

services:
  img-store:
    build: .
    container_name: img-store
    restart: always
    ports:
      - "8882:8080"
    environment:
      - PORT=8080
      - DB_PATH=/app/data
      - IMAGE_TTL=672h
      - MAX_MEMORY_MB=1024
      - MAX_STORAGE_GB=20
      - AUTO_RESET_TTL=true
    volumes:
      - ./imgcache:/app/data
```

- [ ] **Step 3: Commit**
```bash
git add Dockerfile docker-compose.yml
git commit -m "feat: add docker and docker-compose configuration"
```
