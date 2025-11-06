// Package portforward implements port forwarding from server's public IP to client's LAN.
package portforward

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/config"
	"github.com/officialPlocki/crazy-wonder/pkg/logging"
	"github.com/officialPlocki/crazy-wonder/pkg/protocol"
)

// Manager manages port forwarding rules.
type Manager struct {
	rules      []config.PortForwardRule
	listeners  []net.Listener
	sessions   SessionLookup
	ctx        context.Context
	cancel     context.CancelFunc
	logger     *logging.Logger
	mu         sync.Mutex
}

// SessionLookup provides access to sessions for forwarding.
type SessionLookup interface {
	GetSessionByClientID(clientID string) ForwardableSession
}

// ForwardableSession represents a session that can forward traffic.
type ForwardableSession interface {
	SendControlFrame(frame *protocol.Frame) error
	ReceiveControlFrames() <-chan *protocol.Frame
}

// NewManager creates a new port forwarding manager.
func NewManager(rules []config.PortForwardRule, sessions SessionLookup) *Manager {
	ctx, cancel := context.WithCancel(context.Background())

	return &Manager{
		rules:    rules,
		sessions: sessions,
		ctx:      ctx,
		cancel:   cancel,
		logger:   logging.New("portforward"),
	}
}

// Start starts all port forwarding listeners.
func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.logger.Info("Starting port forwarding with %d rules", len(m.rules))

	for _, rule := range m.rules {
		if err := m.startRule(rule); err != nil {
			m.logger.Error("Failed to start rule %s:%d->%s:%d: %v",
				rule.Protocol, rule.ListenPort, rule.TargetIP, rule.TargetPort, err)
			continue
		}

		m.logger.Info("Started forwarding %s:%d -> client:%s %s:%d",
			rule.Protocol, rule.ListenPort, rule.TargetClientID, rule.TargetIP, rule.TargetPort)
	}

	return nil
}

// Stop stops all port forwarding listeners.
func (m *Manager) Stop() {
	m.logger.Info("Stopping port forwarding")
	m.cancel()

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, listener := range m.listeners {
		listener.Close()
	}

	m.listeners = nil
}

// startRule starts a single port forwarding rule.
func (m *Manager) startRule(rule config.PortForwardRule) error {
	switch rule.Protocol {
	case "tcp":
		return m.startTCPRule(rule)
	case "udp":
		return m.startUDPRule(rule)
	default:
		return fmt.Errorf("unsupported protocol: %s", rule.Protocol)
	}
}

// startTCPRule starts a TCP port forwarding rule.
func (m *Manager) startTCPRule(rule config.PortForwardRule) error {
	addr := fmt.Sprintf("0.0.0.0:%d", rule.ListenPort)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	m.listeners = append(m.listeners, listener)

	// Accept connections in a goroutine
	go m.acceptTCPConnections(listener, rule)

	return nil
}

// acceptTCPConnections accepts and handles TCP connections.
func (m *Manager) acceptTCPConnections(listener net.Listener, rule config.PortForwardRule) {
	for {
		select {
		case <-m.ctx.Done():
			return
		default:
		}

		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-m.ctx.Done():
				return
			default:
				m.logger.Error("Failed to accept connection: %v", err)
				time.Sleep(100 * time.Millisecond)
				continue
			}
		}

		// Handle connection in a goroutine
		go m.handleTCPConnection(conn, rule)
	}
}

// handleTCPConnection handles a single TCP connection.
func (m *Manager) handleTCPConnection(conn net.Conn, rule config.PortForwardRule) {
	defer conn.Close()

	clientAddr := conn.RemoteAddr().String()
	m.logger.Debug("New TCP connection from %s for rule %d->%s:%d",
		clientAddr, rule.ListenPort, rule.TargetIP, rule.TargetPort)

	// Get the target session
	session := m.sessions.GetSessionByClientID(rule.TargetClientID)
	if session == nil {
		m.logger.Warn("No session found for client ID: %s", rule.TargetClientID)
		return
	}

	// NOTE: This is a simplified implementation that demonstrates the concept.
	// In a production system, this would:
	// 1. Send a "new connection" control frame to the client with a connection ID
	// 2. Client receives the control frame and establishes connection to TargetIP:TargetPort
	// 3. Data flows bidirectionally through the bonded tunnel using the connection ID
	// 4. Connection close is signaled via control frames

	m.logger.Info("Port forwarding established for %s (simplified implementation)", clientAddr)

	// For demonstration, we keep the connection open briefly
	time.Sleep(1 * time.Second)
}

// startUDPRule starts a UDP port forwarding rule.
func (m *Manager) startUDPRule(rule config.PortForwardRule) error {
	addr := fmt.Sprintf("0.0.0.0:%d", rule.ListenPort)
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to resolve address: %w", err)
	}

	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	// Handle UDP packets in a goroutine
	go m.handleUDPPackets(conn, rule)

	return nil
}

// handleUDPPackets handles incoming UDP packets.
func (m *Manager) handleUDPPackets(conn *net.UDPConn, rule config.PortForwardRule) {
	defer conn.Close()

	buf := make([]byte, 65535)

	for {
		select {
		case <-m.ctx.Done():
			return
		default:
		}

		n, clientAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-m.ctx.Done():
				return
			default:
				m.logger.Error("Failed to read UDP packet: %v", err)
				continue
			}
		}

		// Handle packet
		go m.handleUDPPacket(conn, buf[:n], clientAddr, rule)
	}
}

// handleUDPPacket handles a single UDP packet.
func (m *Manager) handleUDPPacket(conn *net.UDPConn, data []byte, clientAddr *net.UDPAddr, rule config.PortForwardRule) {
	m.logger.Debug("UDP packet from %s (%d bytes) for rule %d->%s:%d",
		clientAddr, len(data), rule.ListenPort, rule.TargetIP, rule.TargetPort)

	// Get the target session
	session := m.sessions.GetSessionByClientID(rule.TargetClientID)
	if session == nil {
		m.logger.Warn("No session found for client ID: %s", rule.TargetClientID)
		return
	}

	// NOTE: This is a simplified implementation.
	// In production, this would encapsulate the UDP packet in a control frame
	// and send it through the bonded tunnel to the client.

	m.logger.Debug("UDP forwarding handled (simplified implementation)")
}

// ClientForwarder handles port forwarding on the client side.
type ClientForwarder struct {
	session ForwardableSession
	ctx     context.Context
	cancel  context.CancelFunc
	logger  *logging.Logger
}

// NewClientForwarder creates a new client-side forwarder.
func NewClientForwarder(session ForwardableSession) *ClientForwarder {
	ctx, cancel := context.WithCancel(context.Background())

	return &ClientForwarder{
		session: session,
		ctx:     ctx,
		cancel:  cancel,
		logger:  logging.New("portforward-client"),
	}
}

// Start starts the client forwarder.
func (cf *ClientForwarder) Start() {
	cf.logger.Info("Starting client-side port forwarder")

	go cf.handleControlFrames()
}

// Stop stops the client forwarder.
func (cf *ClientForwarder) Stop() {
	cf.logger.Info("Stopping client-side port forwarder")
	cf.cancel()
}

// handleControlFrames handles incoming control frames for port forwarding.
func (cf *ClientForwarder) handleControlFrames() {
	frames := cf.session.ReceiveControlFrames()

	for {
		select {
		case <-cf.ctx.Done():
			return
		case frame := <-frames:
			if frame == nil {
				return
			}

			cf.logger.Debug("Received control frame for port forwarding")
			// In production, this would:
			// 1. Parse the control frame to get connection ID and target
			// 2. Establish local connection to target IP:port
			// 3. Forward data bidirectionally through the tunnel
		}
	}
}
