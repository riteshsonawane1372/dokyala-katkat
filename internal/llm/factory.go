package llm

import (
	"fmt"

	"github.com/dokyala/katkat/internal/config"
)

func NewClient(cfg config.LLMConfig) (Client, error) {
	switch cfg.Provider {
	case "ollama":
		return NewOllamaClient(cfg.BaseURL, cfg.Model, cfg.Temperature, cfg.Think), nil
	case "openai", "lmstudio", "openai-compatible":
		return NewOpenAIClient(cfg.BaseURL, cfg.APIKey, cfg.Model, cfg.Temperature), nil
	default:
		return nil, fmt.Errorf("unknown provider %q (supported: ollama, openai, openai-compatible)", cfg.Provider)
	}
}
