package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type OllamaClient struct {
	baseURL     string
	model       string
	temperature float64
	think       bool
}

func NewOllamaClient(baseURL, model string, temperature float64, think bool) *OllamaClient {
	return &OllamaClient{baseURL: baseURL, model: model, temperature: temperature, think: think}
}

type ollamaRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
	Think    *bool     `json:"think,omitempty"`
	Options  struct {
		Temperature float64 `json:"temperature"`
	} `json:"options"`
}

type ollamaChunk struct {
	Message struct {
		Content  string `json:"content"`
		Thinking string `json:"thinking"` // native thinking field (Ollama >= 0.7)
	} `json:"message"`
	Done bool `json:"done"`
}

func (c *OllamaClient) StreamChat(ctx context.Context, messages []Message, out chan<- StreamToken, errCh chan<- error) {
	go func() {
		defer close(out)
		defer close(errCh)

		req := ollamaRequest{
			Model:    c.model,
			Messages: messages,
			Stream:   true,
		}
		req.Options.Temperature = c.temperature
		if c.think {
			t := true
			req.Think = &t
		}

		body, err := json.Marshal(req)
		if err != nil {
			errCh <- fmt.Errorf("marshal: %w", err)
			return
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/chat", bytes.NewReader(body))
		if err != nil {
			errCh <- fmt.Errorf("create request: %w", err)
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(httpReq)
		if err != nil {
			errCh <- fmt.Errorf("ollama request: %w", err)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			errCh <- fmt.Errorf("ollama returned %d — is the model pulled?", resp.StatusCode)
			return
		}

		parser := &thinkParser{}
		scanner := bufio.NewScanner(resp.Body)
		// Some models produce very long thinking blocks; increase buffer.
		scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return
			default:
			}
			line := scanner.Bytes()
			if len(line) == 0 {
				continue
			}
			var chunk ollamaChunk
			if err := json.Unmarshal(line, &chunk); err != nil {
				continue
			}

			// Native thinking field (Ollama native thinking API).
			if chunk.Message.Thinking != "" {
				out <- StreamToken{Text: chunk.Message.Thinking, IsThinking: true}
			}

			// Content field — run through parser to handle inline <think> tags.
			if chunk.Message.Content != "" {
				thinkText, respText := parser.feed(chunk.Message.Content)
				if thinkText != "" {
					out <- StreamToken{Text: thinkText, IsThinking: true}
				}
				if respText != "" {
					out <- StreamToken{Text: respText, IsThinking: false}
				}
			}

			if chunk.Done {
				// Flush any buffered partial tag as response text.
				if leftover := parser.buf.String(); leftover != "" {
					out <- StreamToken{Text: leftover, IsThinking: false}
				}
				return
			}
		}
		if err := scanner.Err(); err != nil && ctx.Err() == nil {
			errCh <- fmt.Errorf("reading stream: %w", err)
		}
	}()
}
