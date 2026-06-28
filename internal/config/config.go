package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server ServerConfig  `yaml:"server"`
	Agents []AgentConfig `yaml:"agents"`
	Debate DebateConfig  `yaml:"debate"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
}

type AgentConfig struct {
	Name         string    `yaml:"name"`
	Color        string    `yaml:"color"`
	Role         string    `yaml:"role"`
	SystemPrompt string    `yaml:"system_prompt"`
	LLM          LLMConfig `yaml:"llm"`
}

type LLMConfig struct {
	Provider    string  `yaml:"provider"`
	Model       string  `yaml:"model"`
	BaseURL     string  `yaml:"base_url"`
	APIKey      string  `yaml:"api_key"`
	Temperature float64 `yaml:"temperature"`
	Think       bool    `yaml:"think"`
}

type DebateConfig struct {
	MaxRounds int `yaml:"max_rounds"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if len(cfg.Agents) != 2 {
		return nil, fmt.Errorf("config must define exactly 2 agents, got %d", len(cfg.Agents))
	}
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Debate.MaxRounds == 0 {
		cfg.Debate.MaxRounds = 20
	}
	return &cfg, nil
}
