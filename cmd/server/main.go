package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/dokyala/katkat/internal/api"
	"github.com/dokyala/katkat/internal/config"
	"github.com/dokyala/katkat/internal/debate"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to config file")
	port := flag.Int("port", 0, "override server port from config")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *port != 0 {
		cfg.Server.Port = *port
	}

	log.Printf("[STARTUP] ══════════════════════════════════")
	log.Printf("[STARTUP]  Dokyala Katkat — LLM Debate Arena")
	log.Printf("[STARTUP] ══════════════════════════════════")

	// Check connectivity for each agent's LLM.
	for _, agent := range cfg.Agents {
		checkLLM(agent)
	}

	orchestrator, err := debate.NewOrchestrator(cfg)
	if err != nil {
		log.Fatalf("[STARTUP] Failed to init orchestrator: %v", err)
	}

	srv := api.New(cfg, orchestrator)
	addr := fmt.Sprintf(":%d", cfg.Server.Port)

	log.Printf("[STARTUP] Agent A: %s (%s) → %s/%s",
		cfg.Agents[0].Name, cfg.Agents[0].Role,
		cfg.Agents[0].LLM.Provider, cfg.Agents[0].LLM.Model)
	log.Printf("[STARTUP] Agent B: %s (%s) → %s/%s",
		cfg.Agents[1].Name, cfg.Agents[1].Role,
		cfg.Agents[1].LLM.Provider, cfg.Agents[1].LLM.Model)
	log.Printf("[STARTUP] Max rounds: %d", cfg.Debate.MaxRounds)
	log.Printf("[STARTUP] Open your browser → http://localhost%s", addr)

	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatalf("[SERVER] Fatal: %v", err)
	}
}

func checkLLM(agent config.AgentConfig) {
	llm := agent.LLM
	var checkURL string
	switch llm.Provider {
	case "ollama":
		checkURL = llm.BaseURL + "/api/tags"
	case "openai", "openai-compatible", "lmstudio":
		checkURL = llm.BaseURL + "/v1/models"
	default:
		log.Printf("[STARTUP] %s: skipping connectivity check for provider %q", agent.Name, llm.Provider)
		return
	}

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(checkURL)
	if err != nil {
		log.Printf("[STARTUP] WARNING — %s: cannot reach %s at %s", agent.Name, llm.Provider, llm.BaseURL)
		log.Printf("[STARTUP]   → Is %s running? (error: %v)", llm.Provider, err)
		return
	}
	resp.Body.Close()

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusUnauthorized {
		log.Printf("[STARTUP] %s: ✓ %s reachable at %s (model: %s)", agent.Name, llm.Provider, llm.BaseURL, llm.Model)
	} else {
		log.Printf("[STARTUP] WARNING — %s: %s returned HTTP %d", agent.Name, llm.Provider, resp.StatusCode)
	}
}
