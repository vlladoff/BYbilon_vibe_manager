package main

import (
	"context"
	"log"

	"github.com/joho/godotenv"
	"github.com/vlladoff/ai-tools-api/internal/firecrawl"
	"github.com/vlladoff/ai-tools-api/internal/gemini"
	"github.com/vlladoff/ai-tools-api/internal/jina"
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

	log.Printf("Clients initialized: gemini=%v, jina=%v, firecrawl=%v",
		geminiClient != nil, jinaClient != nil, firecrawlClient != nil)
}
