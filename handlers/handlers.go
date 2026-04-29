package handlers

import (
	"img-store/models"
	"img-store/storage"
	"net/http"

	"github.com/gin-gonic/gin"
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
