package replicate

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type Client struct {
	apiKey     string
	httpClient *http.Client
	baseURL    string
}

type SeedreamRequest struct {
	Size                      string   `json:"size"`
	Width                     int      `json:"width"`
	Height                    int      `json:"height"`
	Prompt                    string   `json:"prompt"`
	MaxImages                 int      `json:"max_images"`
	ImageInput                []string `json:"image_input"`
	AspectRatio               string   `json:"aspect_ratio"`
	SequentialImageGeneration string   `json:"sequential_image_generation"`
}

type ReplicateRequest struct {
	Input interface{} `json:"input"`
}

type ReplicateResponse struct {
	ID     string      `json:"id"`
	Status string      `json:"status"`
	Output []string    `json:"output"`
	Error  interface{} `json:"error"`
}

type Response struct {
	ImageData []byte
	Error     error
}

func NewClient() (*Client, error) {
	apiKey := os.Getenv("REPLICATE_API_TOKEN")
	if apiKey == "" {
		return nil, fmt.Errorf("REPLICATE_API_TOKEN environment variable is not set")
	}

	return &Client{
		apiKey:  apiKey,
		baseURL: "https://api.replicate.com/v1",
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}, nil
}

func (c *Client) GenerateImage(ctx context.Context, imageData []byte, prompt string) (*Response, error) {
	if prompt == "" {
		return &Response{Error: fmt.Errorf("prompt cannot be empty")}, nil
	}

	imageURL, err := c.uploadImage(imageData)
	if err != nil {
		return &Response{Error: fmt.Errorf("failed to upload image: %w", err)}, nil
	}

	req := ReplicateRequest{
		Input: SeedreamRequest{
			Size:                      "2K",
			Width:                     2048,
			Height:                    2048,
			Prompt:                    prompt,
			MaxImages:                 1,
			ImageInput:                []string{imageURL},
			AspectRatio:               "match_input_image",
			SequentialImageGeneration: "disabled",
		},
	}

	return c.sendRequest(ctx, req)
}

func (c *Client) uploadImage(imageData []byte) (string, error) {
	imageBase64 := base64.StdEncoding.EncodeToString(imageData)
	return fmt.Sprintf("data:image/jpeg;base64,%s", imageBase64), nil
}

func (c *Client) sendRequest(ctx context.Context, req ReplicateRequest) (*Response, error) {
	jsonData, err := json.Marshal(req)
	if err != nil {
		return &Response{Error: fmt.Errorf("failed to marshal request: %w", err)}, nil
	}

	url := fmt.Sprintf("%s/models/bytedance/seedream-4/predictions", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return &Response{Error: fmt.Errorf("failed to create HTTP request: %w", err)}, nil
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Prefer", "wait")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return &Response{Error: fmt.Errorf("failed to send HTTP request: %w", err)}, nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return &Response{Error: fmt.Errorf("failed to read response body: %w", err)}, nil
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return &Response{Error: fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))}, nil
	}

	var replicateResp ReplicateResponse
	if err := json.Unmarshal(body, &replicateResp); err != nil {
		return &Response{Error: fmt.Errorf("failed to unmarshal response: %w", err)}, nil
	}

	if replicateResp.Error != nil {
		return &Response{Error: fmt.Errorf("API error: %v", replicateResp.Error)}, nil
	}

	if replicateResp.Status == "processing" {
		return c.waitForProcessing(ctx, replicateResp.ID), nil
	}

	if replicateResp.Status != "succeeded" {
		return &Response{Error: fmt.Errorf("prediction failed with status: %s", replicateResp.Status)}, nil
	}

	if len(replicateResp.Output) == 0 {
		return &Response{Error: fmt.Errorf("no output in response")}, nil
	}

	imageData, err := c.downloadImage(ctx, replicateResp.Output[0])
	if err != nil {
		return &Response{Error: fmt.Errorf("failed to download image: %w", err)}, nil
	}

	return &Response{ImageData: imageData}, nil
}

func (c *Client) downloadImage(ctx context.Context, imageURL string) ([]byte, error) {
	httpReq, err := http.NewRequestWithContext(ctx, "GET", imageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to download image: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to download image, status: %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

func (c *Client) waitForProcessing(ctx context.Context, predictionID string) *Response {
	url := fmt.Sprintf("%s/predictions/%s", c.baseURL, predictionID)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	timeout := time.After(5 * time.Minute)

	for {
		select {
		case <-ticker.C:
			httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
			if err != nil {
				return &Response{Error: fmt.Errorf("failed to create status request: %w", err)}
			}

			httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

			resp, err := c.httpClient.Do(httpReq)
			if err != nil {
				return &Response{Error: fmt.Errorf("failed to get status: %w", err)}
			}

			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				return &Response{Error: fmt.Errorf("failed to read status response: %w", err)}
			}

			if resp.StatusCode != http.StatusOK {
				return &Response{Error: fmt.Errorf("status request failed: %d", resp.StatusCode)}
			}

			var statusResp ReplicateResponse
			if err := json.Unmarshal(body, &statusResp); err != nil {
				return &Response{Error: fmt.Errorf("failed to unmarshal status response: %w", err)}
			}

			if statusResp.Status == "succeeded" {
				if len(statusResp.Output) == 0 {
					return &Response{Error: fmt.Errorf("no output in completed prediction")}
				}

				imageData, err := c.downloadImage(ctx, statusResp.Output[0])
				if err != nil {
					return &Response{Error: fmt.Errorf("failed to download completed image: %w", err)}
				}

				return &Response{ImageData: imageData}
			}

			if statusResp.Status == "failed" {
				return &Response{Error: fmt.Errorf("prediction failed: %v", statusResp.Error)}
			}

		case <-timeout:
			return &Response{Error: fmt.Errorf("prediction timed out after 5 minutes")}

		case <-ctx.Done():
			return &Response{Error: fmt.Errorf("context cancelled")}
		}
	}
}
