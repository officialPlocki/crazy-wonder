// Client entrypoint for the multi-WAN bonding VPN.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/config"
	"github.com/officialPlocki/crazy-wonder/pkg/control"
	"github.com/officialPlocki/crazy-wonder/pkg/crypto"
	"github.com/officialPlocki/crazy-wonder/pkg/logging"
	"github.com/officialPlocki/crazy-wonder/pkg/metrics"
	"github.com/officialPlocki/crazy-wonder/pkg/session"
	"github.com/officialPlocki/crazy-wonder/pkg/transport"
	"github.com/officialPlocki/crazy-wonder/pkg/tun"
)

var (
	configPath = flag.String("config", "configs/client.yaml", "Path to configuration file")
	logLevel   = flag.String("log-level", "", "Log level (overrides config)")
)

func main() {
	flag.Parse()

	// Load configuration
	cfg, err := config.LoadClientConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Override log level if specified
	if *logLevel != "" {
		cfg.LogLevel = *logLevel
	}

	// Initialize logging
	logging.Init(logging.ParseLogLevel(cfg.LogLevel), "client")
	logger := logging.New("main")

	logger.Info("Starting Multi-WAN Bonding VPN Client")
	logger.Info("Client ID: %s", cfg.ClientID)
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

	// Create links to server
	logger.Info("Creating %d links to server", len(cfg.ServerEndpoints))
	var links []*transport.Link

	for i, endpoint := range cfg.ServerEndpoints {
		linkConfig := transport.LinkConfig{
			ID:         fmt.Sprintf("link-%d", i),
			RemoteAddr: endpoint,
		}

		// Use local bind address if specified
		if i < len(cfg.LocalBindAddresses) && cfg.LocalBindAddresses[i] != "" {
			linkConfig.LocalAddr = cfg.LocalBindAddresses[i]
		}

		link, err := transport.NewLink(linkConfig)
		if err != nil {
			logger.Error("Failed to create link to %s: %v", endpoint, err)
			continue
		}

		links = append(links, link)
		logger.Info("Created link %s: local=%s remote=%s", link.ID, link.LocalAddr, link.RemoteAddr)
	}

	if len(links) == 0 {
		logger.Error("No links could be established")
		os.Exit(1)
	}

	// Generate session ID (in production, this would be negotiated with server)
	sessionID := uint32(time.Now().Unix() % 1000000)

	// Determine health check interval
	healthCheckInterval := time.Duration(cfg.HealthCheckInterval) * time.Second
	if cfg.Health.ProbeIntervalSeconds > 0 {
		healthCheckInterval = time.Duration(cfg.Health.ProbeIntervalSeconds) * time.Second
	}

	// Create session
	sessionConfig := session.SessionConfig{
		SessionID:           sessionID,
		Links:               links,
		Tun:                 tunDev,
		Encryptor:           encryptor,
		HealthCheckEnabled:  true,
		HealthCheckInterval: healthCheckInterval,
	}

	sess := session.NewSession(sessionConfig)

	// Start session
	if err := sess.Start(); err != nil {
		logger.Error("Failed to start session: %v", err)
		os.Exit(1)
	}

	logger.Info("Session started with ID %d", sessionID)

	// Start control plane
	var controlServer *control.Server
	if cfg.Control.Enabled {
		provider := &ClientSessionProvider{session: sess}
		controlServer, err = control.NewServer(cfg.Control, provider)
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

	logger.Info("Client is running. Press Ctrl+C to stop.")

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	logger.Info("Shutting down...")

	// Cleanup
	if controlServer != nil {
		controlServer.Stop()
	}

	sess.Stop()

	logger.Info("Shutdown complete")
}

// ClientSessionProvider provides session information for the control API.
type ClientSessionProvider struct {
	session *session.Session
}

// GetSessionStatus returns the status of the client's session.
func (p *ClientSessionProvider) GetSessionStatus() []control.SessionStatus {
	// Return simplified status for client
	status := control.SessionStatus{
		ID:       fmt.Sprintf("%d", p.session.ID),
		ClientID: "local",
		Active:   true,
		Links:    []control.LinkStatus{},
	}

	for _, link := range p.session.Links {
		status.Links = append(status.Links, control.LinkStatus{
			ID:         link.ID,
			RemoteAddr: link.RemoteAddr.String(),
			IsUp:       true,
		})
	}

	return []control.SessionStatus{status}
}

// GetSessionByID returns a specific session by ID.
func (p *ClientSessionProvider) GetSessionByID(id string) *control.SessionStatus {
	statuses := p.GetSessionStatus()
	for _, status := range statuses {
		if status.ID == id {
			return &status
		}
	}
	return nil
}
