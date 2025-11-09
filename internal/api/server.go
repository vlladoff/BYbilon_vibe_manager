package api

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/vlladoff/ai-tools-api/internal/firecrawl"
	"github.com/vlladoff/ai-tools-api/internal/gemini"
	geminiweb "github.com/vlladoff/ai-tools-api/internal/gemini-web"
	"github.com/vlladoff/ai-tools-api/internal/jina"
)

type Server struct {
	gemini      *gemini.Client
	geminiWeb   *geminiweb.PlaywrightClient
	jina        *jina.Client
	firecrawl   *firecrawl.Client
	httpServer  *http.Server
}

func NewServer(
	gemini *gemini.Client,
	geminiWeb *geminiweb.PlaywrightClient,
	jina *jina.Client,
	firecrawl *firecrawl.Client,
	port string,
) *Server {
	s := &Server{
		gemini:    gemini,
		geminiWeb: geminiWeb,
		jina:      jina,
		firecrawl: firecrawl,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/process-images", s.handleProcessImages)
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
