package api

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/vlladoff/ai-tools-api/internal/firecrawl"
	"github.com/vlladoff/ai-tools-api/internal/gemini"
	"github.com/vlladoff/ai-tools-api/internal/jina"
	"github.com/vlladoff/ai-tools-api/internal/replicate"
)

type Server struct {
	gemini     *gemini.Client
	jina       *jina.Client
	firecrawl  *firecrawl.Client
	replicate  *replicate.Client
	httpServer *http.Server
}

func NewServer(
	gemini *gemini.Client,
	jina *jina.Client,
	firecrawl *firecrawl.Client,
	replicateClient *replicate.Client,
	port string,
) *Server {
	s := &Server{
		gemini:    gemini,
		jina:      jina,
		firecrawl: firecrawl,
		replicate: replicateClient,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/process-images", s.handleProcessImages)
	// Use Firecrawl by default (faster and more efficient)
	mux.HandleFunc("/api/etsy-listing", s.handleEtsyListingFirecrawl)
	// Legacy Jina-based endpoint (fallback)
	mux.HandleFunc("/api/etsy-listing-jina", s.handleEtsyListing)
	mux.HandleFunc("/api/generate-images", s.handleGenerateImages)
	mux.HandleFunc("/health", s.handleHealth)

	s.httpServer = &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  300 * time.Second,
		WriteTimeout: 300 * time.Second,
	}

	return s
}

func (s *Server) Start() error {
	log.Printf("Starting server on %s", s.httpServer.Addr)
	return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}
