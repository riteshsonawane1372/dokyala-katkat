package llm

import "context"

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// StreamToken is a single streamed unit — either response text or thinking text.
type StreamToken struct {
	Text       string
	IsThinking bool
}

// Client streams tokens from an LLM.
type Client interface {
	StreamChat(ctx context.Context, messages []Message, out chan<- StreamToken, errCh chan<- error)
}
