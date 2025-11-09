package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/vlladoff/ai-tools-api/internal/api"
	"github.com/vlladoff/ai-tools-api/internal/firecrawl"
	"github.com/vlladoff/ai-tools-api/internal/gemini"
	"github.com/vlladoff/ai-tools-api/internal/jina"
	"github.com/vlladoff/ai-tools-api/internal/replicate"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: .env file not found: %v", err)
	}

	ctx := context.Background()

	geminiClient, err := gemini.NewClient(ctx)
	if err != nil {
		log.Fatalf("Failed to create Gemini client: %v", err)
	}
	defer geminiClient.Close()

	jinaClient, err := jina.NewClient()
	if err != nil {
		log.Fatalf("Failed to create Jina client: %v", err)
	}

	firecrawlClient, err := firecrawl.NewClient()
	if err != nil {
		log.Fatalf("Failed to create Firecrawl client: %v", err)
	}

	replicateClient, err := replicate.NewClient()
	if err != nil {
		log.Fatalf("Failed to create Replicate client: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := api.NewServer(geminiClient, jinaClient, firecrawlClient, replicateClient, port)

	go func() {
		if err := server.Start(); err != nil {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	log.Printf("Server started on port %s", port)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server shutdown error: %v", err)
	}

	log.Println("Server stopped")
}
