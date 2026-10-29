// Server entrypoint for the multi-WAN bonding VPN.
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/config"
	"github.com/officialPlocki/crazy-wonder/pkg/control"
	"github.com/officialPlocki/crazy-wonder/pkg/crypto"
	"github.com/officialPlocki/crazy-wonder/pkg/dhcp"
	"github.com/officialPlocki/crazy-wonder/pkg/logging"
	"github.com/officialPlocki/crazy-wonder/pkg/metrics"
	"github.com/officialPlocki/crazy-wonder/pkg/portforward"
	"github.com/officialPlocki/crazy-wonder/pkg/protocol"
	"github.com/officialPlocki/crazy-wonder/pkg/session"
	"github.com/officialPlocki/crazy-wonder/pkg/transport"
	"github.com/officialPlocki/crazy-wonder/pkg/tun"
)

var (
	configPath = flag.String("config", "configs/server.yaml", "Path to configuration file")
	logLevel   = flag.String("log-level", "", "Log level (overrides config)")
)

func main() {
	flag.Parse()

	// Load configuration
	cfg, err := config.LoadServerConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Override log level if specified
	if *logLevel != "" {
		cfg.LogLevel = *logLevel
	}

	// Initialize logging
	logging.Init(logging.ParseLogLevel(cfg.LogLevel), "server")
	logger := logging.New("main")

	logger.Info("Starting Multi-WAN Bonding VPN Server")
	logger.Info("Config: %s", *configPath)

	// Initialize metrics
	if cfg.Metrics.Enabled {
		metrics.Init()
		if err := metrics.StartServer(cfg.Metrics.ListenAddress); err != nil {
			logger.Error("Failed to start metrics server: %v", err)
		} else {
			logger.Info("Metrics server started on %s", cfg.Metrics.ListenAddress)
		}
	}

	// Create TUN interface
	logger.Info("Creating TUN interface: %s", cfg.TunInterfaceName)
	tunDev, err := tun.Open(cfg.TunInterfaceName, cfg.TunMTU)
	if err != nil {
		logger.Error("Failed to create TUN interface: %v", err)
		os.Exit(1)
	}
	defer tunDev.Close()

	logger.Info("TUN interface created: %s (MTU: %d)", tunDev.Name, tunDev.MTU)
	logger.Info("Please configure the interface with: sudo ip addr add %s dev %s && sudo ip link set %s up",
		cfg.TunCIDR, tunDev.Name, tunDev.Name)

	// Initialize encryption
	encryptor, err := crypto.NewEncryptor(cfg.Encryption.Enabled, cfg.Encryption.Key)
	if err != nil {
		logger.Error("Failed to initialize encryption: %v", err)
		os.Exit(1)
	}

	if cfg.Encryption.Enabled {
		logger.Info("Encryption enabled: %s", cfg.Encryption.Cipher)
	} else {
		logger.Warn("Encryption DISABLED - traffic will be sent in plaintext")
	}

	// Create session manager
	sessionMgr := NewServerSessionManager(tunDev, encryptor, cfg)

	// Start UDP listeners
	logger.Info("Starting UDP listeners on %d addresses", len(cfg.ListenAddresses))
	for _, addr := range cfg.ListenAddresses {
		listener, err := transport.NewListener(addr)
		if err != nil {
			logger.Error("Failed to create listener on %s: %v", addr, err)
			continue
		}

		logger.Info("Listening on %s", addr)

		// Start receiver for this listener
		go sessionMgr.HandleListener(listener)
	}

	// Start DHCP server if enabled
	var dhcpServer *dhcp.Server
	if cfg.Dhcp.Enabled {
		dhcpServer, err = dhcp.NewServer(cfg.Dhcp)
		if err != nil {
			logger.Warn("Failed to create DHCP server: %v", err)
		} else {
			if err := dhcpServer.Start(); err != nil {
				logger.Error("Failed to start DHCP server: %v", err)
			} else {
				logger.Info("DHCP server started")
			}
		}
	}

	// Start control plane
	var controlServer *control.Server
	if cfg.Control.Enabled {
		controlServer, err = control.NewServer(cfg.Control, sessionMgr)
		if err != nil {
			logger.Warn("Failed to create control server: %v", err)
		} else {
			if err := controlServer.Start(); err != nil {
				logger.Error("Failed to start control server: %v", err)
			} else {
				logger.Info("Control API started on %s", cfg.Control.ListenAddress)
			}
		}
	}

	// Start port forwarding if enabled
	var portForwardMgr *portforward.Manager
	if cfg.PortForwarding.Enabled && len(cfg.PortForwarding.Rules) > 0 {
		portForwardMgr = portforward.NewManager(cfg.PortForwarding.Rules, sessionMgr)
		if err := portForwardMgr.Start(); err != nil {
			logger.Error("Failed to start port forwarding: %v", err)
		} else {
			logger.Info("Port forwarding started with %d rules", len(cfg.PortForwarding.Rules))
		}
	}

	logger.Info("Server is running. Press Ctrl+C to stop.")

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	logger.Info("Shutting down...")

	// Cleanup
	if portForwardMgr != nil {
		portForwardMgr.Stop()
	}
	if controlServer != nil {
		controlServer.Stop()
	}
	if dhcpServer != nil {
		dhcpServer.Stop()
	}

	sessionMgr.Stop()

	logger.Info("Shutdown complete")
}

// ServerSessionManager manages server-side sessions.
type ServerSessionManager struct {
	tun       *tun.TunDevice
	encryptor *crypto.Encryptor
	config    *config.ServerConfig

	mu       sync.RWMutex
	sessions map[string]*ServerSession // Key: clientID

	ctx    context.Context
	cancel context.CancelFunc

	logger *logging.Logger
}

// ServerSession represents a server-side session with a client.
type ServerSession struct {
	ClientID  string
	SessionID uint32
	Session   *session.Session
	Links     map[string]*net.UDPAddr // Link ID -> remote address
	LastSeen  time.Time
}

// NewServerSessionManager creates a new server session manager.
func NewServerSessionManager(tunDev *tun.TunDevice, encryptor *crypto.Encryptor, cfg *config.ServerConfig) *ServerSessionManager {
	ctx, cancel := context.WithCancel(context.Background())

	return &ServerSessionManager{
		tun:       tunDev,
		encryptor: encryptor,
		config:    cfg,
		sessions:  make(map[string]*ServerSession),
		ctx:       ctx,
		cancel:    cancel,
		logger:    logging.New("session-manager"),
	}
}

// HandleListener handles incoming frames from a UDP listener.
func (sm *ServerSessionManager) HandleListener(listener *transport.Listener) {
	buf := make([]byte, 65535)

	for {
		select {
		case <-sm.ctx.Done():
			return
		default:
		}

		n, remoteAddr, err := listener.ReceiveFrom(buf)
		if err != nil {
			sm.logger.Error("Failed to receive: %v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Parse frame
		var frame protocol.Frame
		if err := frame.UnmarshalBinary(buf[:n]); err != nil {
			sm.logger.Warn("Failed to parse frame from %s: %v", remoteAddr, err)
			continue
		}

		// Handle frame
		sm.handleFrame(&frame, remoteAddr, listener)
	}
}

// handleFrame processes an incoming frame.
func (sm *ServerSessionManager) handleFrame(frame *protocol.Frame, remoteAddr *net.UDPAddr, listener *transport.Listener) {
	// Extract client ID from session ID (simplified - in production, use a proper mapping)
	clientID := fmt.Sprintf("client-%d", frame.SessionID)

	sm.mu.Lock()
	sess, exists := sm.sessions[clientID]
	if !exists {
		// Create new session
		sm.logger.Info("New client session: %s from %s", clientID, remoteAddr)
		sess = sm.createSession(clientID, frame.SessionID)
		sm.sessions[clientID] = sess
	}

	// Update last seen
	sess.LastSeen = time.Now()

	// Update link mapping
	linkID := fmt.Sprintf("link-%d", frame.LinkID)
	sess.Links[linkID] = remoteAddr

	sm.mu.Unlock()

	// For now, simplified handling - in production, forward to session for processing
	sm.logger.Debug("Received frame from %s: session=%d, seq=%d, link=%d",
		clientID, frame.SessionID, frame.SequenceNumber, frame.LinkID)
}

// createSession creates a new server session.
func (sm *ServerSessionManager) createSession(clientID string, sessionID uint32) *ServerSession {
	// Note: This is a simplified implementation
	// In production, you would create proper links and session objects

	sess := &ServerSession{
		ClientID:  clientID,
		SessionID: sessionID,
		Links:     make(map[string]*net.UDPAddr),
		LastSeen:  time.Now(),
	}

	sm.logger.Info("Created session for client %s", clientID)

	return sess
}

// Stop stops the session manager.
func (sm *ServerSessionManager) Stop() {
	sm.logger.Info("Stopping session manager")
	sm.cancel()

	sm.mu.Lock()
	defer sm.mu.Unlock()

	for _, sess := range sm.sessions {
		if sess.Session != nil {
			sess.Session.Stop()
		}
	}
}

// GetSessionByClientID implements portforward.SessionLookup.
func (sm *ServerSessionManager) GetSessionByClientID(clientID string) portforward.ForwardableSession {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	// Return nil for simplified implementation
	// In production, return the actual session
	return nil
}

// GetSessionStatus implements control.SessionProvider.
func (sm *ServerSessionManager) GetSessionStatus() []control.SessionStatus {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	var statuses []control.SessionStatus
	for _, sess := range sm.sessions {
		status := control.SessionStatus{
			ID:       fmt.Sprintf("%d", sess.SessionID),
			ClientID: sess.ClientID,
			Active:   time.Since(sess.LastSeen) < 30*time.Second,
			Links:    []control.LinkStatus{},
		}

		for linkID, addr := range sess.Links {
			status.Links = append(status.Links, control.LinkStatus{
				ID:         linkID,
				RemoteAddr: addr.String(),
				IsUp:       true,
			})
		}

		statuses = append(statuses, status)
	}

	return statuses
}

// GetSessionByID implements control.SessionProvider.
func (sm *ServerSessionManager) GetSessionByID(id string) *control.SessionStatus {
	statuses := sm.GetSessionStatus()
	for _, status := range statuses {
		if status.ID == id {
			return &status
		}
	}
	return nil
}
