package jina

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

const (
	baseURL     = "https://r.jina.ai/"
	tokenBudget = "50000"
	timeout     = 60 * time.Second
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
