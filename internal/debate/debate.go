package debate

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/dokyala/katkat/internal/config"
	"github.com/dokyala/katkat/internal/llm"
)

type EventType string

const (
	EventThinkToken EventType = "think_token"
	EventToken      EventType = "token"
	EventTurnEnd    EventType = "turn_end"
	EventStopped    EventType = "stopped"
	EventError      EventType = "error"
)

type Event struct {
	Type    EventType `json:"type"`
	Agent   string    `json:"agent,omitempty"`
	Color   string    `json:"color,omitempty"`
	Role    string    `json:"role,omitempty"`
	Token   string    `json:"token,omitempty"`
	Content string    `json:"content,omitempty"`
	Round   int       `json:"round,omitempty"`
	Message string    `json:"message,omitempty"`
}

type Agent struct {
	cfg    config.AgentConfig
	client llm.Client
}

type Orchestrator struct {
	agents    [2]*Agent
	maxRounds int
}

func NewOrchestrator(cfg *config.Config) (*Orchestrator, error) {
	o := &Orchestrator{maxRounds: cfg.Debate.MaxRounds}
	for i, agentCfg := range cfg.Agents {
		client, err := llm.NewClient(agentCfg.LLM)
		if err != nil {
			return nil, fmt.Errorf("agent %q: %w", agentCfg.Name, err)
		}
		o.agents[i] = &Agent{cfg: agentCfg, client: client}
	}
	return o, nil
}

// Run starts the debate and sends events to eventCh until ctx is cancelled or maxRounds is reached.
func (o *Orchestrator) Run(ctx context.Context, topic string, eventCh chan<- Event) {
	defer close(eventCh)

	log.Printf("[DEBATE] ════ Starting debate ════")
	log.Printf("[DEBATE] Topic: %q", topic)
	log.Printf("[DEBATE] %s vs %s — max %d rounds",
		o.agents[0].cfg.Name, o.agents[1].cfg.Name, o.maxRounds)

	histories := [2][]llm.Message{
		{{Role: "system", Content: o.agents[0].cfg.SystemPrompt}},
		{{Role: "system", Content: o.agents[1].cfg.SystemPrompt}},
	}

	topicMsg := fmt.Sprintf("Debate topic: \"%s\"\n\nMake your opening argument.", topic)
	histories[0] = append(histories[0], llm.Message{Role: "user", Content: topicMsg})

	for round := 1; round <= o.maxRounds; round++ {
		for turn := 0; turn < 2; turn++ {
			select {
			case <-ctx.Done():
				log.Printf("[DEBATE] Stopped by user during round %d, %s's turn", round, o.agents[turn].cfg.Name)
				eventCh <- Event{Type: EventStopped}
				return
			default:
			}

			agent := o.agents[turn]
			opponent := o.agents[1-turn]
			model := agent.cfg.LLM.Provider + "/" + agent.cfg.LLM.Model

			log.Printf("[DEBATE] Round %d/%d — %s → %s (waiting for response…)",
				round, o.maxRounds, agent.cfg.Name, model)

			out := make(chan llm.StreamToken, 64)
			errCh := make(chan error, 1)
			agent.client.StreamChat(ctx, histories[turn], out, errCh)

			var respBuf strings.Builder
			respTokens, thinkTokens := 0, 0

		streamLoop:
			for {
				select {
				case <-ctx.Done():
					log.Printf("[DEBATE] Stopped mid-stream (%s, round %d)", agent.cfg.Name, round)
					eventCh <- Event{Type: EventStopped}
					return
				case err, ok := <-errCh:
					if ok && err != nil {
						log.Printf("[DEBATE] ERROR from %s (%s): %v", agent.cfg.Name, model, err)
						eventCh <- Event{Type: EventError, Message: fmt.Sprintf("%s: %v", agent.cfg.Name, err)}
						return
					}
				case tok, ok := <-out:
					if !ok {
						break streamLoop
					}
					if tok.IsThinking {
						thinkTokens++
						eventCh <- Event{
							Type:  EventThinkToken,
							Agent: agent.cfg.Name,
							Color: agent.cfg.Color,
							Role:  agent.cfg.Role,
							Token: tok.Text,
							Round: round,
						}
					} else {
						respTokens++
						respBuf.WriteString(tok.Text)
						eventCh <- Event{
							Type:  EventToken,
							Agent: agent.cfg.Name,
							Color: agent.cfg.Color,
							Role:  agent.cfg.Role,
							Token: tok.Text,
							Round: round,
						}
					}
				}
			}

			response := strings.TrimSpace(respBuf.String())
			if response == "" {
				log.Printf("[DEBATE] ERROR: empty response from %s (%s)", agent.cfg.Name, model)
				eventCh <- Event{Type: EventError, Message: "empty response from " + agent.cfg.Name}
				return
			}

			log.Printf("[DEBATE] Round %d/%d — %s done (%d response tokens, %d think tokens) → handing to %s",
				round, o.maxRounds, agent.cfg.Name, respTokens, thinkTokens, opponent.cfg.Name)

			eventCh <- Event{
				Type:    EventTurnEnd,
				Agent:   agent.cfg.Name,
				Color:   agent.cfg.Color,
				Role:    agent.cfg.Role,
				Content: response,
				Round:   round,
			}

			histories[turn] = append(histories[turn], llm.Message{Role: "assistant", Content: response})

			opponentIdx := 1 - turn
			opponentPrompt := fmt.Sprintf("[%s argues]: %s\n\nNow counter this.", agent.cfg.Name, response)
			histories[opponentIdx] = append(histories[opponentIdx], llm.Message{Role: "user", Content: opponentPrompt})
		}
	}

	log.Printf("[DEBATE] ════ Complete — reached max rounds (%d) ════", o.maxRounds)
	eventCh <- Event{Type: EventStopped, Message: fmt.Sprintf("Reached max rounds (%d)", o.maxRounds)}
}
