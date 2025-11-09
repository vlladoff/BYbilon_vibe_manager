package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
)

type ProcessImagesRequest struct {
	Images []string `json:"images"`
	Prompt string   `json:"prompt"`
}

type ProcessImagesResponse struct {
	Results []string `json:"results"`
	Error   string   `json:"error,omitempty"`
}

func (s *Server) handleProcessImages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ProcessImagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("Failed to decode request: %v", err)
		respondJSON(w, http.StatusBadRequest, ProcessImagesResponse{
			Error: "Invalid request body",
		})
		return
	}

	if len(req.Images) == 0 {
		respondJSON(w, http.StatusBadRequest, ProcessImagesResponse{
			Error: "No images provided",
		})
		return
	}

	if req.Prompt == "" {
		req.Prompt = "Process this image"
	}

	log.Printf("Processing %d images with prompt: %s", len(req.Images), req.Prompt)

	results := make([]string, 0, len(req.Images))
	ctx := r.Context()

	for i, imageBase64 := range req.Images {
		log.Printf("Processing image %d/%d", i+1, len(req.Images))

		imageData, err := base64.StdEncoding.DecodeString(imageBase64)
		if err != nil {
			log.Printf("Failed to decode image %d: %v", i+1, err)
			respondJSON(w, http.StatusBadRequest, ProcessImagesResponse{
				Error: "Invalid base64 image data",
			})
			return
		}

		resultData, err := s.processImage(ctx, imageData, req.Prompt)
		if err != nil {
			log.Printf("Failed to process image %d: %v", i+1, err)
			respondJSON(w, http.StatusInternalServerError, ProcessImagesResponse{
				Error: "Failed to process image: " + err.Error(),
			})
			return
		}

		resultBase64 := base64.StdEncoding.EncodeToString(resultData)
		results = append(results, resultBase64)

		log.Printf("Successfully processed image %d/%d", i+1, len(req.Images))
	}

	respondJSON(w, http.StatusOK, ProcessImagesResponse{
		Results: results,
	})
}

func (s *Server) processImage(ctx context.Context, imageData []byte, prompt string) ([]byte, error) {
	return s.geminiWeb.EditImageFree(ctx, imageData, nil, prompt)
}

func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
