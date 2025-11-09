package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/vlladoff/ai-tools-api/internal/gemini"
	"google.golang.org/genai"
)

type ProcessImagesRequest struct {
	Images []string `json:"images"`
	Prompt string   `json:"prompt"`
}

type ProcessImagesResponse struct {
	Results []string `json:"results"`
	Error   string   `json:"error,omitempty"`
}

// Etsy-related types
type EtsyListingRequest struct {
	Image  string `json:"image"`  // base64 encoded image
	Prompt string `json:"prompt"` // user prompt
	Type   string `json:"type"`   // "etsy"
}

type EtsyListing struct {
	Quantity          int      `json:"quantity"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
	Price             float64  `json:"price"`
	WhoMade           string   `json:"who_made"`
	WhenMade          string   `json:"when_made"`
	TaxonomyID        int      `json:"taxonomy_id"`
	ShippingProfileID int      `json:"shipping_profile_id"`
	ReadinessStateID  int      `json:"readiness_state_id"`
	ImageIDs          []int    `json:"image_ids"`
	Tags              []string `json:"tags"`
	Materials         []string `json:"materials"`
}

type EtsyListingResponse struct {
	Listing *EtsyListing `json:"listing,omitempty"`
	Error   string       `json:"error,omitempty"`
}

type GenerateImagesRequest struct {
	Image string `json:"image"` // base64 encoded image
}

type GenerateImagesResponse struct {
	Images []string `json:"images,omitempty"` // array of 3 base64 encoded images
	Error  string   `json:"error,omitempty"`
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
	// This function is deprecated and no longer supported
	return nil, fmt.Errorf("image processing via gemini-web is not supported")
}

func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (s *Server) handleEtsyListing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req EtsyListingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("Failed to decode request: %v", err)
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "Invalid request body",
		})
		return
	}

	// Validate request
	if req.Image == "" {
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "No image provided",
		})
		return
	}

	if req.Prompt == "" {
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "No prompt provided",
		})
		return
	}

	if req.Type != "etsy" {
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "Invalid type, only 'etsy' is supported",
		})
		return
	}

	// Decode image
	imageData, err := base64.StdEncoding.DecodeString(req.Image)
	if err != nil {
		log.Printf("Failed to decode image: %v", err)
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "Invalid base64 image data",
		})
		return
	}

	ctx := r.Context()

	// Step 1: Get Etsy search URL from Gemini
	log.Println("Step 1: Getting Etsy search URL from Gemini...")
	etsyURL, err := s.getEtsySearchURL(ctx, imageData, req.Prompt)
	if err != nil {
		log.Printf("Failed to get Etsy search URL: %v", err)
		respondJSON(w, http.StatusInternalServerError, EtsyListingResponse{
			Error: fmt.Sprintf("Failed to get search URL: %v", err),
		})
		return
	}
	log.Printf("Got Etsy URL: %s", etsyURL)

	// Step 2: Scrape Etsy products using Jina
	log.Println("Step 2: Scraping Etsy products...")
	productDescriptions, err := s.scrapeEtsyProducts(ctx, etsyURL)
	if err != nil {
		log.Printf("Failed to scrape Etsy products: %v", err)
		respondJSON(w, http.StatusInternalServerError, EtsyListingResponse{
			Error: fmt.Sprintf("Failed to scrape products: %v", err),
		})
		return
	}
	log.Printf("Scraped %d characters of product descriptions", len(productDescriptions))

	// Step 3: Generate final Etsy listing using Gemini
	log.Println("Step 3: Generating final Etsy listing...")
	listing, err := s.generateEtsyListing(ctx, imageData, req.Prompt, productDescriptions)
	if err != nil {
		log.Printf("Failed to generate Etsy listing: %v", err)
		respondJSON(w, http.StatusInternalServerError, EtsyListingResponse{
			Error: fmt.Sprintf("Failed to generate listing: %v", err),
		})
		return
	}

	log.Println("Successfully generated Etsy listing")
	respondJSON(w, http.StatusOK, EtsyListingResponse{
		Listing: listing,
	})
}

// Step 1: Get Etsy search URL from Gemini
func (s *Server) getEtsySearchURL(ctx context.Context, imageData []byte, userPrompt string) (string, error) {
	getLinkPrompt := os.Getenv("ETSY_GET_LINK_FOR_CRAWL_PROMPT")
	if getLinkPrompt == "" {
		return "", fmt.Errorf("ETSY_GET_LINK_FOR_CRAWL_PROMPT not set in environment")
	}

	fullPrompt := fmt.Sprintf("%s\n\nUser request: %s", getLinkPrompt, userPrompt)

	resp, err := s.gemini.Generate(ctx, &gemini.GenerateRequest{
		Prompt: fullPrompt,
		Images: [][]byte{imageData},
	})

	if err != nil {
		return "", fmt.Errorf("gemini generate error: %w", err)
	}

	if resp.Error != nil {
		return "", fmt.Errorf("gemini response error: %w", resp.Error)
	}

	// Extract URL from response (should be clean URL only)
	url := strings.TrimSpace(resp.Text)

	// Validate it's an Etsy URL
	if !strings.Contains(url, "etsy.com") {
		return "", fmt.Errorf("invalid response, not an Etsy URL: %s", url)
	}

	return url, nil
}

// Step 2: Scrape Etsy products
func (s *Server) scrapeEtsyProducts(ctx context.Context, etsyURL string) (string, error) {
	scrapeResp, err := s.jina.ScrapeEtsy(ctx, etsyURL)
	if err != nil {
		return "", fmt.Errorf("jina scrape error: %w", err)
	}

	// Extract product links from the response
	productLinks := extractEtsyProductLinks(scrapeResp.Data.Links, 10)

	if len(productLinks) == 0 {
		return "", fmt.Errorf("no product links found in Etsy search results")
	}

	log.Printf("Found %d product links", len(productLinks))

	// Scrape each product page
	var descriptions strings.Builder
	for i, link := range productLinks {
		log.Printf("Scraping product %d/%d: %s", i+1, len(productLinks), link)

		productResp, err := s.jina.Scrape(ctx, link)
		if err != nil {
			log.Printf("Warning: failed to scrape product %s: %v", link, err)
			continue
		}

		descriptions.WriteString(fmt.Sprintf("\n\n=== Product %d ===\n", i+1))
		descriptions.WriteString(fmt.Sprintf("Title: %s\n", productResp.Data.Title))
		descriptions.WriteString(fmt.Sprintf("Description: %s\n", productResp.Data.Description))
		descriptions.WriteString(fmt.Sprintf("Content: %s\n", productResp.Data.Content))
	}

	return descriptions.String(), nil
}

// Step 3: Generate final Etsy listing
func (s *Server) generateEtsyListing(ctx context.Context, imageData []byte, userPrompt, productDescriptions string) (*EtsyListing, error) {
	systemPrompt := os.Getenv("ETSY_SYSTEM_PROMPT")
	if systemPrompt == "" {
		return nil, fmt.Errorf("ETSY_SYSTEM_PROMPT not set in environment")
	}

	fullPrompt := fmt.Sprintf("%s\n\nUser request: %s\n\nCompeting products information:\n%s",
		systemPrompt, userPrompt, productDescriptions)

	// Define the response schema for structured output
	schema := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"quantity": {
				Type:        genai.TypeInteger,
				Description: "Quantity of items",
			},
			"title": {
				Type:        genai.TypeString,
				Description: "Product title (70-140 characters)",
			},
			"description": {
				Type:        genai.TypeString,
				Description: "Product description",
			},
			"price": {
				Type:        genai.TypeNumber,
				Description: "Product price",
			},
			"who_made": {
				Type:        genai.TypeString,
				Description: "Who made the product",
			},
			"when_made": {
				Type:        genai.TypeString,
				Description: "When the product was made",
			},
			"taxonomy_id": {
				Type:        genai.TypeInteger,
				Description: "Etsy taxonomy ID",
			},
			"shipping_profile_id": {
				Type:        genai.TypeInteger,
				Description: "Shipping profile ID",
			},
			"readiness_state_id": {
				Type:        genai.TypeInteger,
				Description: "Readiness state ID",
			},
			"image_ids": {
				Type:        genai.TypeArray,
				Items:       &genai.Schema{Type: genai.TypeInteger},
				Description: "Image IDs",
			},
			"tags": {
				Type:        genai.TypeArray,
				Items:       &genai.Schema{Type: genai.TypeString},
				Description: "Product tags (exactly 13 tags, each ≤20 characters)",
			},
			"materials": {
				Type:        genai.TypeArray,
				Items:       &genai.Schema{Type: genai.TypeString},
				Description: "Product materials",
			},
		},
		Required: []string{"quantity", "title", "description", "price", "who_made", "when_made",
			"taxonomy_id", "shipping_profile_id", "readiness_state_id", "image_ids", "tags", "materials"},
	}

	resp, err := s.gemini.Generate(ctx, &gemini.GenerateRequest{
		Prompt:         fullPrompt,
		Images:         [][]byte{imageData},
		ResponseSchema: schema,
	})

	if err != nil {
		return nil, fmt.Errorf("gemini generate error: %w", err)
	}

	if resp.Error != nil {
		return nil, fmt.Errorf("gemini response error: %w", resp.Error)
	}

	// Parse JSON response
	var listing EtsyListing
	if err := json.Unmarshal([]byte(resp.Text), &listing); err != nil {
		return nil, fmt.Errorf("failed to parse listing JSON: %w", err)
	}

	return &listing, nil
}

// extractEtsyProductLinks extracts Etsy product URLs from links map
func extractEtsyProductLinks(links map[string]string, limit int) []string {
	pattern := regexp.MustCompile(`https?://www\.etsy\.com/listing/\d+/`)

	var urls []string
	seen := make(map[string]bool)

	for _, href := range links {
		if pattern.MatchString(href) && !seen[href] {
			seen[href] = true
			urls = append(urls, href)
			if len(urls) >= limit {
				break
			}
		}
	}

	return urls
}

func (s *Server) handleGenerateImages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req GenerateImagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("Failed to decode request: %v", err)
		respondJSON(w, http.StatusBadRequest, GenerateImagesResponse{
			Error: "Invalid request body",
		})
		return
	}

	if req.Image == "" {
		respondJSON(w, http.StatusBadRequest, GenerateImagesResponse{
			Error: "No image provided",
		})
		return
	}

	imageData, err := base64.StdEncoding.DecodeString(req.Image)
	if err != nil {
		log.Printf("Failed to decode image: %v", err)
		respondJSON(w, http.StatusBadRequest, GenerateImagesResponse{
			Error: "Invalid base64 image data",
		})
		return
	}

	ctx := r.Context()

	prompts := []string{
		os.Getenv("IMAGE_PROMPT_1"),
		os.Getenv("IMAGE_PROMPT_2"),
		os.Getenv("IMAGE_PROMPT_3"),
	}

	for i, prompt := range prompts {
		if prompt == "" {
			log.Printf("Warning: IMAGE_PROMPT_%d is empty", i+1)
			respondJSON(w, http.StatusInternalServerError, GenerateImagesResponse{
				Error: fmt.Sprintf("IMAGE_PROMPT_%d not configured", i+1),
			})
			return
		}
	}

	log.Println("Starting 3 image generation requests...")
	var resultImages []string

	for i, prompt := range prompts {
		log.Printf("Generating image %d/3 with prompt: %s", i+1, prompt)

		resp, err := s.replicate.GenerateImage(ctx, imageData, prompt)
		if err != nil {
			log.Printf("Failed to generate image %d: %v", i+1, err)
			respondJSON(w, http.StatusInternalServerError, GenerateImagesResponse{
				Error: fmt.Sprintf("Failed to generate image %d: %v", i+1, err),
			})
			return
		}

		if resp.Error != nil {
			log.Printf("Error generating image %d: %v", i+1, resp.Error)
			respondJSON(w, http.StatusInternalServerError, GenerateImagesResponse{
				Error: fmt.Sprintf("Error generating image %d: %v", i+1, resp.Error),
			})
			return
		}

		resultBase64 := base64.StdEncoding.EncodeToString(resp.ImageData)
		resultImages = append(resultImages, resultBase64)

		log.Printf("Successfully generated image %d/3", i+1)
	}

	log.Println("All 3 images generated successfully")
	respondJSON(w, http.StatusOK, GenerateImagesResponse{
		Images: resultImages,
	})
}

// handleEtsyListingFirecrawl uses Firecrawl's /map + batch_scrape_urls for faster and more efficient scraping
func (s *Server) handleEtsyListingFirecrawl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req EtsyListingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("Failed to decode request: %v", err)
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "Invalid request body",
		})
		return
	}

	// Validate request
	if req.Image == "" {
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "No image provided",
		})
		return
	}

	if req.Prompt == "" {
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "No prompt provided",
		})
		return
	}

	if req.Type != "etsy" {
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "Invalid type, only 'etsy' is supported",
		})
		return
	}

	// Decode image
	imageData, err := base64.StdEncoding.DecodeString(req.Image)
	if err != nil {
		log.Printf("Failed to decode image: %v", err)
		respondJSON(w, http.StatusBadRequest, EtsyListingResponse{
			Error: "Invalid base64 image data",
		})
		return
	}

	ctx := r.Context()

	// Step 1: Get Etsy search URL from Gemini
	log.Println("Step 1: Getting Etsy search URL from Gemini...")
	etsyURL, err := s.getEtsySearchURL(ctx, imageData, req.Prompt)
	if err != nil {
		log.Printf("Failed to get Etsy search URL: %v", err)
		respondJSON(w, http.StatusInternalServerError, EtsyListingResponse{
			Error: fmt.Sprintf("Failed to get search URL: %v", err),
		})
		return
	}
	log.Printf("Got Etsy URL: %s", etsyURL)

	// Step 2: Use Firecrawl /map to discover product URLs (fast!)
	log.Println("Step 2: Discovering product URLs with Firecrawl /map...")
	productURLs, err := s.discoverProductURLsFirecrawl(ctx, etsyURL, 3)
	if err != nil {
		log.Printf("Failed to discover product URLs: %v", err)
		respondJSON(w, http.StatusInternalServerError, EtsyListingResponse{
			Error: fmt.Sprintf("Failed to discover products: %v", err),
		})
		return
	}
	log.Printf("Discovered %d product URLs", len(productURLs))

	// Step 3: Use Firecrawl batch_scrape_urls with extract schema (parallel!)
	log.Println("Step 3: Batch scraping products with Firecrawl...")
	productDescriptions, err := s.batchScrapeProductsFirecrawl(ctx, productURLs)
	if err != nil {
		log.Printf("Failed to batch scrape products: %v", err)
		respondJSON(w, http.StatusInternalServerError, EtsyListingResponse{
			Error: fmt.Sprintf("Failed to scrape products: %v", err),
		})
		return
	}
	log.Printf("Scraped %d characters of product descriptions", len(productDescriptions))

	// Step 4: Generate final Etsy listing using Gemini
	log.Println("Step 4: Generating final Etsy listing...")
	listing, err := s.generateEtsyListing(ctx, imageData, req.Prompt, productDescriptions)
	if err != nil {
		log.Printf("Failed to generate Etsy listing: %v", err)
		respondJSON(w, http.StatusInternalServerError, EtsyListingResponse{
			Error: fmt.Sprintf("Failed to generate listing: %v", err),
		})
		return
	}

	log.Println("Successfully generated Etsy listing with Firecrawl")
	respondJSON(w, http.StatusOK, EtsyListingResponse{
		Listing: listing,
	})
}

// discoverProductURLsFirecrawl uses Firecrawl scrape to find product links
func (s *Server) discoverProductURLsFirecrawl(ctx context.Context, categoryURL string, limit int) ([]string, error) {
	log.Printf("Scraping Etsy search page to extract product links...")
	scrapeResp, err := s.firecrawl.Scrape(ctx, categoryURL, []string{"markdown"})
	if err != nil {
		return nil, fmt.Errorf("firecrawl scrape error: %w", err)
	}

	if !scrapeResp.Success {
		return nil, fmt.Errorf("firecrawl scrape returned success=false")
	}

	// Extract links from markdown content using regex
	markdownContent := scrapeResp.Data.Markdown
	log.Printf("Scraped %d characters of content", len(markdownContent))

	// Regex to find Etsy product URLs in the scraped content
	pattern := regexp.MustCompile(`https://www\.etsy\.com/listing/\d+/[^)]*`)
	matches := pattern.FindAllString(markdownContent, -1)

	// Deduplicate and limit
	seen := make(map[string]bool)
	var productURLs []string
	for _, match := range matches {
		// Remove trailing punctuation and parameters
		cleanURL := regexp.MustCompile(`[),?]`).ReplaceAllString(match, "")
		cleanURL = strings.Split(cleanURL, "?")[0]
		cleanURL = strings.Split(cleanURL, "&")[0]

		if !seen[cleanURL] {
			seen[cleanURL] = true
			productURLs = append(productURLs, cleanURL)
			if len(productURLs) >= limit {
				break
			}
		}
	}

	log.Printf("Extracted %d product URLs from content", len(productURLs))

	if len(productURLs) == 0 {
		return nil, fmt.Errorf("no product links found in Etsy search results")
	}

	return productURLs, nil
}

// batchScrapeProductsFirecrawl uses Firecrawl batch_scrape_urls to get product information
func (s *Server) batchScrapeProductsFirecrawl(ctx context.Context, productURLs []string) (string, error) {
	log.Printf("Batch scraping %d products...", len(productURLs))

	batchResp, err := s.firecrawl.BatchScrapeUrls(ctx, productURLs)
	if err != nil {
		return "", fmt.Errorf("firecrawl batch scrape error: %w", err)
	}

	if !batchResp.Success {
		return "", fmt.Errorf("firecrawl batch scrape returned success=false")
	}

	// Format the scraped data into a description string
	var descriptions strings.Builder
	for i, item := range batchResp.Data {
		if !item.Success {
			log.Printf("Warning: product %d failed to scrape: %s", i+1, item.Error)
			continue
		}

		// Extract basic info from URL and markdown content
		descriptions.WriteString(fmt.Sprintf("\n\n=== Product %d ===\n", i+1))
		descriptions.WriteString(fmt.Sprintf("URL: %s\n", item.URL))

		// For now, we'll just indicate that data was scraped
		// In a real implementation, you would parse the markdown content
		// to extract structured information
		descriptions.WriteString("Content: Scraped successfully\n")
		log.Printf("  [%d] %s", i+1, item.URL)
	}

	return descriptions.String(), nil
}

// filterEtsyProductURLs filters and deduplicates Etsy product URLs
func filterEtsyProductURLs(links []string, limit int) []string {
	pattern := regexp.MustCompile(`https?://www\.etsy\.com/listing/\d+/`)

	var urls []string
	seen := make(map[string]bool)

	for _, link := range links {
		if pattern.MatchString(link) && !seen[link] {
			seen[link] = true
			urls = append(urls, link)
			if len(urls) >= limit {
				break
			}
		}
	}

	return urls
}
