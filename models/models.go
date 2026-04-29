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
