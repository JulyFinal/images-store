# img_store Restoration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Restore the deleted source code for `img_store`, a Go + BadgerDB image storage service with asynchronous upload capabilities.

**Architecture:** A Gin-based web server that enqueues write operations to a buffered channel consumed by a background worker, ensuring low-latency responses while persisting data and indexes to BadgerDB.

**Tech Stack:** Go 1.23+, Gin, BadgerDB v3.

---

### Task 1: Project Initialization

**Files:**
- Create: `go.mod`
- Create: `main.go` (skeleton)

- [ ] **Step 1: Initialize Go module**

Run: `go mod init img-store && go get github.com/gin-gonic/gin github.com/dgraph-io/badger/v3`

- [ ] **Step 2: Create a skeleton main.go**

```go
package main

import (
	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.Default()
	r.GET("/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "pong"})
	})
	r.Run(":8080")
}
```

- [ ] **Step 3: Verify skeleton runs**

Run: `go run main.go` in background, then `curl http://localhost:8080/ping`
Expected: `{"message":"pong"}`

- [ ] **Step 4: Commit**

```bash
git add go.mod go.sum main.go
git commit -m "chore: initialize project with gin"
```

### Task 2: Data Models

**Files:**
- Create: `models/models.go`

- [ ] **Step 1: Define request/response structs**

```go
package models

type ImageUploadRequest struct {
	Name    string `json:"name" binding:"required"`
	Base64  string `json:"base64" binding:"required"`
	Project string `json:"project"`
}

type BatchUploadRequest struct {
	Images []ImageUploadRequest `json:"images" binding:"required"`
}

type DeleteRequest struct {
	Names    []string `json:"names"`
	Projects []string `json:"projects"`
}
```

- [ ] **Step 2: Commit**

```bash
git add models/models.go
git commit -m "feat: define data models"
```

### Task 3: Storage Layer & Async Worker

**Files:**
- Create: `storage/storage.go`

- [ ] **Step 1: Define Storage struct and Open method**

```go
package storage

import (
	"img-store/models"
	"github.com/dgraph-io/badger/v3"
)

type Storage struct {
	db    *badger.DB
	queue chan models.ImageUploadRequest
}

func NewStorage(path string) (*Storage, error) {
	db, err := badger.Open(badger.DefaultOptions(path))
	if err != nil {
		return nil, err
	}
	s := &Storage{
		db:    db,
		queue: make(chan models.ImageUploadRequest, 1000),
	}
	go s.worker()
	return s, nil
}
```

- [ ] **Step 2: Implement the worker**

```go
func (s *Storage) worker() {
	for req := range s.queue {
		s.db.Update(func(txn *badger.Txn) error {
			// Write image
			txn.Set([]byte("img:"+req.Name), []byte(req.Base64))
			// Write index if project exists
			if req.Project != "" {
				txn.Set([]byte("idx:"+req.Project+":"+req.Name), []byte{1})
				txn.Set([]byte("meta:"+req.Name), []byte(req.Project))
			}
			return nil
		})
	}
}

func (s *Storage) Enqueue(req models.ImageUploadRequest) {
	s.queue <- req
}

func (s *Storage) Close() {
	close(s.queue)
	s.db.Close()
}
```

- [ ] **Step 3: Implement GetImage**

```go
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
	return string(val), err
}
```

- [ ] **Step 4: Commit**

```bash
git add storage/storage.go
git commit -m "feat: implement storage layer and async worker"
```

### Task 4: Delete Logic

**Files:**
- Modify: `storage/storage.go`

- [ ] **Step 1: Implement Delete method**

```go
func (s *Storage) Delete(req models.DeleteRequest) error {
	return s.db.Update(func(txn *badger.Txn) error {
		// Delete specific names
		for _, name := range req.Names {
			s.deleteSingle(txn, name)
		}
		// Delete projects
		for _, proj := range req.Projects {
			opts := badger.DefaultIteratorOptions
			opts.PrefetchValues = false
			it := txn.NewIterator(opts)
			prefix := []byte("idx:" + proj + ":")
			for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
				key := it.Item().Key()
				name := string(key[len(prefix):])
				s.deleteSingle(txn, name)
				txn.Delete(key) // Delete index entry
			}
			it.Close()
		}
		return nil
	})
}

func (s *Storage) deleteSingle(txn *badger.Txn, name string) {
	// Find project to clean index
	item, err := txn.Get([]byte("meta:" + name))
	if err == nil {
		proj, _ := item.ValueCopy(nil)
		txn.Delete([]byte("idx:" + string(proj) + ":" + name))
	}
	txn.Delete([]byte("img:" + name))
	txn.Delete([]byte("meta:" + name))
}
```

- [ ] **Step 2: Commit**

```bash
git commit -am "feat: implement delete logic with project indexing"
```

### Task 5: Handlers & Main Assembly

**Files:**
- Create: `handlers/handlers.go`
- Modify: `main.go`

- [ ] **Step 1: Create handlers**

```go
package handlers

import (
	"img-store/models"
	"img-store/storage"
	"github.com/gin-gonic/gin"
	"net/http"
)

type Server struct {
	store *storage.Storage
}

func NewServer(s *storage.Storage) *Server {
	return &Server{store: s}
}

func (s *Server) Upload(c *gin.Context) {
	var req models.ImageUploadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	s.store.Enqueue(req)
	c.JSON(http.StatusOK, gin.H{"status": "queued"})
}

func (s *Server) GetImage(c *gin.Context) {
	name := c.Param("name")
	val, err := s.store.GetImage(name)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.String(http.StatusOK, val)
}

func (s *Server) Delete(c *gin.Context) {
	var req models.DeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := s.store.Delete(req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (s *Server) UploadBatch(c *gin.Context) {
	var req models.BatchUploadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	for _, img := range req.Images {
		s.store.Enqueue(img)
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "queued_count": len(req.Images)})
}
```

- [ ] **Step 2: Assemble in main.go**

```go
package main

import (
	"img-store/handlers"
	"img-store/storage"
	"log"
	"os"
)

func main() {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./data"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	store, err := storage.NewStorage(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	srv := handlers.NewServer(store)
	
	r := gin.Default()
	r.POST("/upload", srv.Upload)
	r.POST("/upload/batch", srv.UploadBatch)
	r.GET("/image/:name", srv.GetImage)
	r.POST("/delete", srv.Delete)
	
	r.Run(":" + port)
}
```

- [ ] **Step 3: Commit**

```bash
git add handlers/handlers.go main.go
git commit -m "feat: assemble server and handlers"
```

### Task 6: Final Verification

- [ ] **Step 1: Build the binary**

Run: `go build -o img-server main.go`

- [ ] **Step 2: Run verification script (Python Client)**

Create `test_client.py` using the source provided in the initial prompt, then run a test script to verify all endpoints.

- [ ] **Step 3: Commit and Cleanup**

```bash
git add test_client.py
git commit -m "test: add verification script"
```
