package gemini

import (
	"context"
	"fmt"
	"os"

	"google.golang.org/genai"
)

type Client struct {
	client *genai.Client
}

type GenerateRequest struct {
	Prompt       string
	Images       [][]byte
	ResponseSchema *genai.Schema
}

type Response struct {
	Text  string
	Error error
}

func NewClient(ctx context.Context) (*Client, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY environment variable is not set")
	}

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}

	return &Client{
		client: client,
	}, nil
}

func (c *Client) Close() error {
	return nil
}

func (c *Client) Generate(ctx context.Context, req *GenerateRequest) (*Response, error) {
	if req.Prompt == "" {
		return &Response{Error: fmt.Errorf("prompt cannot be empty")}, nil
	}

	parts := []*genai.Part{
		{Text: req.Prompt},
	}

	for _, imageData := range req.Images {
		if len(imageData) > 0 {
			parts = append(parts, &genai.Part{
				InlineData: &genai.Blob{
					Data:     imageData,
					MIMEType: "image/jpeg",
				},
			})
		}
	}

	content := []*genai.Content{
		{Parts: parts},
	}

	config := &genai.GenerateContentConfig{}
	temp := float32(0.9)
	config.Temperature = &temp

	if req.ResponseSchema != nil {
		config.ResponseMIMEType = "application/json"
		config.ResponseSchema = req.ResponseSchema
	}

	resp, err := c.client.Models.GenerateContent(ctx, "gemini-2.5-flash", content, config)
	if err != nil {
		return &Response{Error: fmt.Errorf("failed to generate content: %w", err)}, nil
	}

	if len(resp.Candidates) == 0 {
		return &Response{Error: fmt.Errorf("no response candidates received")}, nil
	}

	candidate := resp.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return &Response{Error: fmt.Errorf("no content parts in response")}, nil
	}

	var responseText string
	for _, part := range candidate.Content.Parts {
		if part.Text != "" {
			responseText += part.Text
		}
	}

	if responseText == "" {
		return &Response{Error: fmt.Errorf("no text content in response")}, nil
	}

	return &Response{Text: responseText}, nil
}
