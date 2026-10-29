// Package control provides a control-plane API for monitoring and management.
package control

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/officialPlocki/crazy-wonder/pkg/config"
	"github.com/officialPlocki/crazy-wonder/pkg/logging"
)

// Server represents the control-plane server.
type Server struct {
	config     config.ControlConfig
	httpServer *http.Server
	sessions   SessionProvider
	ctx        context.Context
	cancel     context.CancelFunc
	logger     *logging.Logger
}

// SessionProvider provides session information.
type SessionProvider interface {
	GetSessionStatus() []SessionStatus
	GetSessionByID(id string) *SessionStatus
}

// SessionStatus represents the status of a session.
type SessionStatus struct {
	ID       string       `json:"id"`
	ClientID string       `json:"client_id"`
	Active   bool         `json:"active"`
	Links    []LinkStatus `json:"links"`
	Stats    SessionStats `json:"stats"`
}

// LinkStatus represents the status of a link.
type LinkStatus struct {
	ID            string  `json:"id"`
	RemoteAddr    string  `json:"remote_addr"`
	IsUp          bool    `json:"is_up"`
	RTTMicros     int64   `json:"rtt_micros"`
	LossRate      float64 `json:"loss_rate"`
	BytesSent     uint64  `json:"bytes_sent"`
	BytesReceived uint64  `json:"bytes_received"`
}

// SessionStats represents session-level statistics.
type SessionStats struct {
	PacketsSent     uint64 `json:"packets_sent"`
	PacketsReceived uint64 `json:"packets_received"`
	BytesSent       uint64 `json:"bytes_sent"`
	BytesReceived   uint64 `json:"bytes_received"`
	FailoverEvents  uint64 `json:"failover_events"`
}

// NewServer creates a new control-plane server.
func NewServer(cfg config.ControlConfig, sessions SessionProvider) (*Server, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("control API is not enabled")
	}

	ctx, cancel := context.WithCancel(context.Background())

	server := &Server{
		config:   cfg,
		sessions: sessions,
		ctx:      ctx,
		cancel:   cancel,
		logger:   logging.New("control"),
	}

	return server, nil
}

// Start starts the control-plane server.
func (s *Server) Start() error {
	mux := http.NewServeMux()

	// Register handlers
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/sessions", s.handleSessions)
	mux.HandleFunc("/session/", s.handleSession)
	mux.HandleFunc("/shutdown", s.handleShutdown)

	s.httpServer = &http.Server{
		Addr:    s.config.ListenAddress,
		Handler: mux,
	}

	s.logger.Info("Starting control API on %s", s.config.ListenAddress)

	go func() {
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.logger.Error("Control API error: %v", err)
		}
	}()

	return nil
}

// Stop stops the control-plane server.
func (s *Server) Stop() error {
	s.logger.Info("Stopping control API")
	s.cancel()

	if s.httpServer != nil {
		return s.httpServer.Shutdown(context.Background())
	}

	return nil
}

// handleStatus returns overall status.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessions := s.sessions.GetSessionStatus()

	status := map[string]interface{}{
		"status":         "ok",
		"active_sessions": len(sessions),
		"sessions":       sessions,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

// handleSessions returns all sessions.
func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessions := s.sessions.GetSessionStatus()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sessions)
}

// handleSession returns details for a specific session.
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract session ID from path
	id := r.URL.Path[len("/session/"):]
	if id == "" {
		http.Error(w, "Session ID required", http.StatusBadRequest)
		return
	}

	session := s.sessions.GetSessionByID(id)
	if session == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(session)
}

// handleShutdown handles graceful shutdown requests.
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	s.logger.Info("Shutdown requested via control API")

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"message": "Shutdown initiated",
	})

	// Trigger shutdown in a goroutine to allow response to be sent
	go func() {
		// This would be connected to the main application's shutdown mechanism
		// For now, just log it
		s.logger.Info("Shutdown signal sent")
	}()
}

// SimpleSessionProvider is a simple in-memory session provider.
type SimpleSessionProvider struct {
	mu       sync.RWMutex
	sessions map[string]*SessionStatus
}

// NewSimpleSessionProvider creates a new simple session provider.
func NewSimpleSessionProvider() *SimpleSessionProvider {
	return &SimpleSessionProvider{
		sessions: make(map[string]*SessionStatus),
	}
}

// UpdateSession updates a session's status.
func (p *SimpleSessionProvider) UpdateSession(status SessionStatus) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sessions[status.ID] = &status
}

// RemoveSession removes a session.
func (p *SimpleSessionProvider) RemoveSession(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.sessions, id)
}

// GetSessionStatus returns all session statuses.
func (p *SimpleSessionProvider) GetSessionStatus() []SessionStatus {
	p.mu.RLock()
	defer p.mu.RUnlock()

	result := make([]SessionStatus, 0, len(p.sessions))
	for _, status := range p.sessions {
		result = append(result, *status)
	}

	return result
}

// GetSessionByID returns a specific session's status.
func (p *SimpleSessionProvider) GetSessionByID(id string) *SessionStatus {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.sessions[id]
}
