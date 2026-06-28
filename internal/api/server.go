package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"

	"github.com/dokyala/katkat/internal/config"
	"github.com/dokyala/katkat/internal/debate"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type wsMessage struct {
	Type  string `json:"type"`
	Topic string `json:"topic,omitempty"`
}

type session struct {
	cancel context.CancelFunc
	mu     sync.Mutex
}

type Server struct {
	cfg          *config.Config
	orchestrator *debate.Orchestrator
}

func New(cfg *config.Config, o *debate.Orchestrator) *Server {
	return &Server{cfg: cfg, orchestrator: o}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/config", s.handleConfig)
	mux.Handle("/", http.FileServer(http.Dir("ui")))
	return mux
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	type agentInfo struct {
		Name  string `json:"name"`
		Color string `json:"color"`
		Role  string `json:"role"`
		Model string `json:"model"`
	}
	resp := struct {
		Agents    []agentInfo `json:"agents"`
		MaxRounds int         `json:"max_rounds"`
	}{
		MaxRounds: s.cfg.Debate.MaxRounds,
	}
	for _, a := range s.cfg.Agents {
		resp.Agents = append(resp.Agents, agentInfo{
			Name:  a.Name,
			Color: a.Color,
			Role:  a.Role,
			Model: a.LLM.Provider + "/" + a.LLM.Model,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[WS] Upgrade failed from %s: %v", r.RemoteAddr, err)
		return
	}
	defer conn.Close()

	clientAddr := r.RemoteAddr
	log.Printf("[WS] Client connected: %s", clientAddr)
	defer log.Printf("[WS] Client disconnected: %s", clientAddr)

	var sess session
	defer func() {
		sess.mu.Lock()
		if sess.cancel != nil {
			sess.cancel()
		}
		sess.mu.Unlock()
	}()

	send := func(v any) error {
		data, _ := json.Marshal(v)
		sess.mu.Lock()
		defer sess.mu.Unlock()
		return conn.WriteMessage(websocket.TextMessage, data)
	}

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var msg wsMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			log.Printf("[WS] Bad message from %s: %v", clientAddr, err)
			continue
		}

		switch msg.Type {
		case "start":
			sess.mu.Lock()
			if sess.cancel != nil {
				log.Printf("[WS] Cancelling existing debate for %s", clientAddr)
				sess.cancel()
			}
			ctx, cancel := context.WithCancel(context.Background())
			sess.cancel = cancel
			sess.mu.Unlock()

			topic := msg.Topic
			if topic == "" {
				send(map[string]string{"type": "error", "message": "topic cannot be empty"})
				continue
			}

			log.Printf("[WS] Debate START from %s — topic: %q", clientAddr, topic)

			eventCh := make(chan debate.Event, 64)
			go s.orchestrator.Run(ctx, topic, eventCh)

			go func() {
				for ev := range eventCh {
					if err := send(ev); err != nil {
						log.Printf("[WS] Write error to %s: %v", clientAddr, err)
						return
					}
				}
			}()

		case "stop":
			log.Printf("[WS] Debate STOP from %s", clientAddr)
			sess.mu.Lock()
			if sess.cancel != nil {
				sess.cancel()
				sess.cancel = nil
			}
			sess.mu.Unlock()
		}
	}
}
