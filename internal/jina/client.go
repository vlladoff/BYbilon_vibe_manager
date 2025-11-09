package jina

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
	baseURL     = "https://r.jina.ai/"
	tokenBudget = "50000"
	timeout     = 60 * time.Second
	maxRetries  = 3
	retryDelay  = 2 * time.Second
)

type Client struct {
	apiKey     string
	httpClient *http.Client
}

type ScrapeRequest struct {
	URL string `json:"url"`
}

type ScrapeResponse struct {
	Code   int    `json:"code"`
	Status int    `json:"status"`
	Data   Data   `json:"data"`
	Usage  Usage  `json:"usage,omitempty"`
}

type Data struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	URL         string            `json:"url"`
	Content     string            `json:"content"`
	Links       map[string]string `json:"links,omitempty"`
	Images      map[string]string `json:"images,omitempty"`
}

type Usage struct {
	Tokens int `json:"tokens"`
}

func NewClient() (*Client, error) {
	apiKey := os.Getenv("JINA_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("JINA_API_KEY environment variable is not set")
	}

	return &Client{
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}, nil
}

func (c *Client) Scrape(ctx context.Context, url string) (*ScrapeResponse, error) {
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		if attempt > 1 {
			// Log retry attempt
			log.Printf("Retrying scrape (attempt %d/%d) for %s after error: %v", attempt, maxRetries, url, lastErr)

			// Wait before retrying
			select {
			case <-time.After(retryDelay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		req := ScrapeRequest{
			URL: url,
		}

		body, err := json.Marshal(req)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request: %w", err)
		}

		httpReq, err := http.NewRequestWithContext(ctx, "POST", baseURL, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("failed to create request: %w", err)
		}

		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "application/json")
		httpReq.Header.Set("X-With-Links-Summary", "true")
		httpReq.Header.Set("X-Token-Budget", tokenBudget)
		httpReq.Header.Set("X-Return-Format", "markdown")

		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("failed to execute request: %w", err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			lastErr = fmt.Errorf("API returned status %d, response: %s", resp.StatusCode, string(respBody))
			continue
		}

		var scrapeResp ScrapeResponse
		if err := json.NewDecoder(resp.Body).Decode(&scrapeResp); err != nil {
			resp.Body.Close()
			lastErr = fmt.Errorf("failed to decode response: %w", err)
			continue
		}
		resp.Body.Close()

		// Success!
		if attempt > 1 {
			log.Printf("Successfully scraped %s on attempt %d/%d", url, attempt, maxRetries)
		}
		return &scrapeResp, nil
	}

	return nil, fmt.Errorf("failed after %d attempts, last error: %w", maxRetries, lastErr)
}

// ScrapeEtsy scrapes Etsy search results with special headers for product links extraction
// It will retry up to maxRetries times in case of failures
func (c *Client) ScrapeEtsy(ctx context.Context, url string) (*ScrapeResponse, error) {
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		if attempt > 1 {
			// Log retry attempt
			log.Printf("Retrying Etsy scrape (attempt %d/%d) after error: %v", attempt, maxRetries, lastErr)

			// Wait before retrying
			select {
			case <-time.After(retryDelay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		req := ScrapeRequest{
			URL: url,
		}

		body, err := json.Marshal(req)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request: %w", err)
		}

		httpReq, err := http.NewRequestWithContext(ctx, "POST", baseURL, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("failed to create request: %w", err)
		}

		// Etsy-specific headers for product extraction
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "application/json")
		httpReq.Header.Set("X-Engine", "browser")
		httpReq.Header.Set("X-Target-Selector", "ul[data-results-grid-container]")
		httpReq.Header.Set("X-Wait-For-Selector", "a.v2-listing-card__img")
		httpReq.Header.Set("X-With-Links-Summary", "all")
		httpReq.Header.Set("X-Timeout", "30")
		httpReq.Header.Set("X-Token-Budget", tokenBudget)

		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("failed to execute request: %w", err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			lastErr = fmt.Errorf("API returned status %d, response: %s", resp.StatusCode, string(respBody))
			continue
		}

		var scrapeResp ScrapeResponse
		if err := json.NewDecoder(resp.Body).Decode(&scrapeResp); err != nil {
			resp.Body.Close()
			lastErr = fmt.Errorf("failed to decode response: %w", err)
			continue
		}
		resp.Body.Close()

		// Success!
		if attempt > 1 {
			log.Printf("Successfully scraped Etsy on attempt %d/%d", attempt, maxRetries)
		}
		return &scrapeResp, nil
	}

	return nil, fmt.Errorf("failed after %d attempts, last error: %w", maxRetries, lastErr)
}
