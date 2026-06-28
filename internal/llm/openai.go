package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// OpenAIClient works with any OpenAI-compatible API (OpenAI, LM Studio, etc.)
type OpenAIClient struct {
	baseURL     string
	apiKey      string
	model       string
	temperature float64
}

func NewOpenAIClient(baseURL, apiKey, model string, temperature float64) *OpenAIClient {
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	return &OpenAIClient{baseURL: baseURL, apiKey: apiKey, model: model, temperature: temperature}
}

type openAIRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Stream      bool      `json:"stream"`
	Temperature float64   `json:"temperature"`
}

type openAIChunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"` // used by some reasoning APIs
		} `json:"delta"`
	} `json:"choices"`
}

func (c *OpenAIClient) StreamChat(ctx context.Context, messages []Message, out chan<- StreamToken, errCh chan<- error) {
	go func() {
		defer close(out)
		defer close(errCh)

		req := openAIRequest{
			Model:       c.model,
			Messages:    messages,
			Stream:      true,
			Temperature: c.temperature,
		}

		body, err := json.Marshal(req)
		if err != nil {
			errCh <- fmt.Errorf("marshal: %w", err)
			return
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/chat/completions", bytes.NewReader(body))
		if err != nil {
			errCh <- fmt.Errorf("create request: %w", err)
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if c.apiKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
		}

		resp, err := http.DefaultClient.Do(httpReq)
		if err != nil {
			errCh <- fmt.Errorf("request: %w", err)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			errCh <- fmt.Errorf("api returned %d", resp.StatusCode)
			return
		}

		parser := &thinkParser{}
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return
			default:
			}
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				return
			}
			var chunk openAIChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}
			for _, choice := range chunk.Choices {
				if choice.Delta.ReasoningContent != "" {
					out <- StreamToken{Text: choice.Delta.ReasoningContent, IsThinking: true}
				}
				if choice.Delta.Content != "" {
					thinkText, respText := parser.feed(choice.Delta.Content)
					if thinkText != "" {
						out <- StreamToken{Text: thinkText, IsThinking: true}
					}
					if respText != "" {
						out <- StreamToken{Text: respText, IsThinking: false}
					}
				}
			}
		}
	}()
}
