package firecrawl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

const (
	baseURL          = "https://api.firecrawl.dev/v2"
	searchPath       = "/search"
	scrapePath       = "/scrape"
	mapPath          = "/map"
	batchScrapePath  = "/batch/scrape"
	timeout          = 60 * time.Second
	batchTimeout     = 120 * time.Second
)

type Client struct {
	apiKey     string
	httpClient *http.Client
}

type SearchRequest struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

type SearchResponse struct {
	Success bool `json:"success"`
	Data    struct {
		Web []WebResult `json:"web"`
	} `json:"data"`
}

type WebResult struct {
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Position    int    `json:"position"`
}

type ScrapeRequest struct {
	URL      string   `json:"url"`
	Formats  []string `json:"formats"`
	Includes []string `json:"includes,omitempty"`
	OnlyMain bool     `json:"onlyMain,omitempty"`
}

type ScrapeResponse struct {
	Success bool `json:"success"`
	Data    struct {
		Markdown string `json:"markdown,omitempty"`
		HTML     string `json:"html,omitempty"`
	} `json:"data"`
}

// Map request/response types
type MapRequest struct {
	URL string `json:"url"`
}

type MapResponse struct {
	Success bool                   `json:"success"`
	Links   []string               `json:"links,omitempty"`
	Data    map[string]interface{} `json:"data,omitempty"`
}

// Batch scrape request/response types
type ExtractSchema struct {
	Type       string                 `json:"type"`
	Properties map[string]interface{} `json:"properties"`
	Required   []string               `json:"required,omitempty"`
}

type ExtractConfig struct {
	Schema ExtractSchema `json:"schema"`
	Prompt string        `json:"prompt,omitempty"`
}

type BatchScrapeRequest struct {
	URLs    []string `json:"urls"`
	Formats []string `json:"formats,omitempty"`
}

type BatchScrapeItem struct {
	Success bool                   `json:"success"`
	URL     string                 `json:"url,omitempty"`
	Extract map[string]interface{} `json:"extract,omitempty"`
	Error   string                 `json:"error,omitempty"`
}

type BatchScrapeResponse struct {
	Success bool              `json:"success"`
	Data    []BatchScrapeItem `json:"data"`
}

func NewClient() (*Client, error) {
	apiKey := os.Getenv("FIRECRAWL_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("FIRECRAWL_API_KEY environment variable is not set")
	}

	return &Client{
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}, nil
}

func (c *Client) Search(ctx context.Context, query string, limit int) (*SearchResponse, error) {
	if limit <= 0 {
		limit = 3
	}

	req := SearchRequest{
		Query: query,
		Limit: limit,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", baseURL+searchPath, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API returned status %d, response: %s", resp.StatusCode, string(respBody))
	}

	var searchResp SearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &searchResp, nil
}

func (c *Client) Scrape(ctx context.Context, url string, formats []string) (*ScrapeResponse, error) {
	return c.ScrapeWithOptions(ctx, url, formats, nil)
}

func (c *Client) ScrapeWithOptions(ctx context.Context, url string, formats []string, options map[string]string) (*ScrapeResponse, error) {
	if len(formats) == 0 {
		formats = []string{"markdown"}
	}

	req := ScrapeRequest{
		URL:     url,
		Formats: formats,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", baseURL+scrapePath, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API returned status %d, response: %s", resp.StatusCode, string(respBody))
	}

	var scrapeResp ScrapeResponse
	if err := json.NewDecoder(resp.Body).Decode(&scrapeResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &scrapeResp, nil
}

// Map discovers all links on a page - optimized for fast link discovery
func (c *Client) Map(ctx context.Context, url string) (*MapResponse, error) {
	req := MapRequest{
		URL: url,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", baseURL+mapPath, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status %d, response: %s", resp.StatusCode, string(respBody))
	}

	// Parse raw response to handle different formats
	var rawResp map[string]interface{}
	if err := json.Unmarshal(respBody, &rawResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w, body: %s", err, string(respBody))
	}

	// Log response structure for debugging
	log.Printf("Firecrawl /map response keys: %v", getKeys(rawResp))

	// Extract links from response - could be array, object, or nested in data
	var links []string

	// Check what type links field is
	if linksField, exists := rawResp["links"]; exists {
		log.Printf("Firecrawl /map 'links' field type: %T", linksField)

		// Try as array of objects with url field
		if linksArray, ok := linksField.([]interface{}); ok {
			log.Printf("Firecrawl /map 'links' is array with %d items", len(linksArray))
			for i, link := range linksArray {
				if linkStr, ok := link.(string); ok {
					links = append(links, linkStr)
				} else if linkObj, ok := link.(map[string]interface{}); ok {
					// Try to extract URL from object
					if url, hasURL := linkObj["url"].(string); hasURL {
						links = append(links, url)
						log.Printf("Firecrawl /map extracted URL from links[%d]: %s", i, url)
					} else {
						log.Printf("Firecrawl /map links[%d] object has no 'url' field: %T = %v", i, linkObj)
					}
				} else {
					log.Printf("Firecrawl /map links[%d] is unknown type: %T = %v", i, link)
				}
			}
		} else if linksMap, ok := linksField.(map[string]interface{}); ok {
			// Try as object/map - extract values
			log.Printf("Firecrawl /map 'links' is object/map with %d keys", len(linksMap))
			for key, value := range linksMap {
				if linkStr, ok := value.(string); ok {
					links = append(links, linkStr)
					log.Printf("Firecrawl /map extracted link from key '%s': %s", key, linkStr)
				}
			}
		} else {
			log.Printf("Firecrawl /map 'links' field is unknown type: %T", linksField)
		}
	}

	// If no links found at top level, try in data object
	if len(links) == 0 {
		if data, ok := rawResp["data"].(map[string]interface{}); ok {
			if linksData, ok := data["links"].([]interface{}); ok {
				log.Printf("Firecrawl /map found 'data.links' array with %d items", len(linksData))
				for _, link := range linksData {
					if linkStr, ok := link.(string); ok {
						links = append(links, linkStr)
					}
				}
			}
		}
	}

	success := false
	if s, ok := rawResp["success"].(bool); ok {
		success = s
	}

	return &MapResponse{
		Success: success,
		Links:   links,
		Data:    rawResp,
	}, nil
}

// BatchScrapeUrls scrapes multiple URLs in parallel in markdown format
func (c *Client) BatchScrapeUrls(ctx context.Context, urls []string) (*BatchScrapeResponse, error) {
	if len(urls) == 0 {
		return nil, fmt.Errorf("no URLs provided")
	}

	req := BatchScrapeRequest{
		URLs:    urls,
		Formats: []string{"markdown"},
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Use longer timeout for batch operations
	httpClient := &http.Client{
		Timeout: batchTimeout,
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", baseURL+batchScrapePath, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API returned status %d, response: %s", resp.StatusCode, string(respBody))
	}

	var batchResp BatchScrapeResponse
	if err := json.NewDecoder(resp.Body).Decode(&batchResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &batchResp, nil
}

// getKeys returns keys from a map for debugging
func getKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
