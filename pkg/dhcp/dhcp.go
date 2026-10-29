// Package dhcp provides a minimal DHCPv4 server implementation.
package dhcp

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/config"
	"github.com/officialPlocki/crazy-wonder/pkg/logging"
)

// DHCP message types
const (
	DHCPDiscover = 1
	DHCPOffer    = 2
	DHCPRequest  = 3
	DHCPDecline  = 4
	DHCPAck      = 5
	DHCPNak      = 6
	DHCPRelease  = 7
	DHCPInform   = 8
)

// DHCP options
const (
	OptionSubnetMask       = 1
	OptionRouter           = 3
	OptionDNS              = 6
	OptionRequestedIP      = 50
	OptionLeaseTime        = 51
	OptionMessageType      = 53
	OptionServerIdentifier = 54
	OptionEnd              = 255
)

// Server represents a DHCP server.
type Server struct {
	config config.DhcpConfig
	conn   *net.UDPConn

	// Lease management
	leases   map[string]*Lease
	leasesMu sync.RWMutex

	// IP pool
	ipPool   []net.IP
	poolIdx  int
	poolMu   sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc
	logger *logging.Logger
}

// Lease represents a DHCP lease.
type Lease struct {
	MAC        net.HardwareAddr
	IP         net.IP
	Hostname   string
	Expiry     time.Time
}

// NewServer creates a new DHCP server.
func NewServer(cfg config.DhcpConfig) (*Server, error) {
	logger := logging.New("dhcp")

	if !cfg.Enabled {
		return nil, fmt.Errorf("DHCP server is not enabled")
	}

	// Parse subnet
	_, subnet, err := net.ParseCIDR(cfg.Subnet)
	if err != nil {
		return nil, fmt.Errorf("invalid subnet: %w", err)
	}

	// Parse range
	rangeStart := net.ParseIP(cfg.RangeStart)
	rangeEnd := net.ParseIP(cfg.RangeEnd)
	if rangeStart == nil || rangeEnd == nil {
		return nil, fmt.Errorf("invalid IP range")
	}

	// Build IP pool
	ipPool := buildIPPool(subnet, rangeStart, rangeEnd)
	if len(ipPool) == 0 {
		return nil, fmt.Errorf("empty IP pool")
	}

	ctx, cancel := context.WithCancel(context.Background())

	server := &Server{
		config: cfg,
		leases: make(map[string]*Lease),
		ipPool: ipPool,
		ctx:    ctx,
		cancel: cancel,
		logger: logger,
	}

	logger.Info("DHCP server initialized with %d IPs in pool", len(ipPool))

	return server, nil
}

// Start starts the DHCP server.
func (s *Server) Start() error {
	s.logger.Info("Starting DHCP server on %s", s.config.Interface)

	// Listen on port 67
	addr := &net.UDPAddr{
		IP:   net.IPv4zero,
		Port: 67,
	}

	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}

	s.conn = conn

	// Start serving
	go s.serve()

	// Start lease expiry checker
	go s.expiryChecker()

	return nil
}

// Stop stops the DHCP server.
func (s *Server) Stop() {
	s.logger.Info("Stopping DHCP server")
	s.cancel()
	if s.conn != nil {
		s.conn.Close()
	}
}

// serve handles incoming DHCP requests.
func (s *Server) serve() {
	buf := make([]byte, 1500)

	for {
		select {
		case <-s.ctx.Done():
			return
		default:
		}

		n, clientAddr, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			s.logger.Error("Failed to read: %v", err)
			continue
		}

		// Parse DHCP message (simplified)
		if n < 240 {
			continue
		}

		// Handle in goroutine to avoid blocking
		go s.handleMessage(buf[:n], clientAddr)
	}
}

// handleMessage handles a single DHCP message (simplified implementation).
func (s *Server) handleMessage(data []byte, clientAddr *net.UDPAddr) {
	// This is a simplified DHCP implementation
	// A full implementation would parse all DHCP fields and options properly

	// Extract MAC address (chaddr field at offset 28, 16 bytes)
	mac := net.HardwareAddr(data[28:34])

	// Extract message type from options (simplified)
	msgType := s.extractMessageType(data)

	s.logger.Debug("Received DHCP message type %d from %s", msgType, mac)

	switch msgType {
	case DHCPDiscover:
		s.handleDiscover(data, mac, clientAddr)
	case DHCPRequest:
		s.handleRequest(data, mac, clientAddr)
	case DHCPRelease:
		s.handleRelease(mac)
	}
}

// extractMessageType extracts the DHCP message type from options.
func (s *Server) extractMessageType(data []byte) uint8 {
	// Options start at offset 240
	if len(data) < 241 {
		return 0
	}

	// Look for option 53 (message type)
	for i := 240; i < len(data)-2; {
		opt := data[i]
		if opt == OptionEnd {
			break
		}
		if opt == 0 { // Padding
			i++
			continue
		}

		length := int(data[i+1])
		if opt == OptionMessageType && length == 1 {
			return data[i+2]
		}

		i += 2 + length
	}

	return 0
}

// handleDiscover handles a DHCP DISCOVER message.
func (s *Server) handleDiscover(data []byte, mac net.HardwareAddr, clientAddr *net.UDPAddr) {
	// Allocate or reuse IP
	ip := s.allocateIP(mac)
	if ip == nil {
		s.logger.Warn("No IP available for %s", mac)
		return
	}

	s.logger.Info("Offering %s to %s", ip, mac)

	// Send DHCP OFFER (simplified - would need proper packet construction)
	// For now, just log it
}

// handleRequest handles a DHCP REQUEST message.
func (s *Server) handleRequest(data []byte, mac net.HardwareAddr, clientAddr *net.UDPAddr) {
	// Confirm lease
	lease := s.getLease(mac.String())
	if lease == nil {
		s.logger.Warn("No lease found for %s", mac)
		return
	}

	s.logger.Info("Acknowledging %s for %s", lease.IP, mac)

	// Send DHCP ACK (simplified)
	// For now, just log it
}

// handleRelease handles a DHCP RELEASE message.
func (s *Server) handleRelease(mac net.HardwareAddr) {
	s.leasesMu.Lock()
	defer s.leasesMu.Unlock()

	delete(s.leases, mac.String())
	s.logger.Info("Released lease for %s", mac)
}

// allocateIP allocates an IP address for a MAC.
func (s *Server) allocateIP(mac net.HardwareAddr) net.IP {
	macStr := mac.String()

	// Check if already has a lease
	lease := s.getLease(macStr)
	if lease != nil {
		return lease.IP
	}

	// Allocate new IP
	s.poolMu.Lock()
	defer s.poolMu.Unlock()

	if s.poolIdx >= len(s.ipPool) {
		return nil // Pool exhausted
	}

	ip := s.ipPool[s.poolIdx]
	s.poolIdx++

	// Create lease
	s.leasesMu.Lock()
	s.leases[macStr] = &Lease{
		MAC:    mac,
		IP:     ip,
		Expiry: time.Now().Add(time.Duration(s.config.LeaseTime) * time.Second),
	}
	s.leasesMu.Unlock()

	return ip
}

// getLease retrieves a lease by MAC address.
func (s *Server) getLease(macStr string) *Lease {
	s.leasesMu.RLock()
	defer s.leasesMu.RUnlock()
	return s.leases[macStr]
}

// expiryChecker periodically removes expired leases.
func (s *Server) expiryChecker() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.removeExpiredLeases()
		}
	}
}

// removeExpiredLeases removes expired leases from the map.
func (s *Server) removeExpiredLeases() {
	now := time.Now()

	s.leasesMu.Lock()
	defer s.leasesMu.Unlock()

	for mac, lease := range s.leases {
		if now.After(lease.Expiry) {
			delete(s.leases, mac)
			s.logger.Info("Lease expired for %s", mac)
		}
	}
}

// buildIPPool creates a pool of IP addresses from a range.
func buildIPPool(subnet *net.IPNet, start, end net.IP) []net.IP {
	var pool []net.IP

	startInt := binary.BigEndian.Uint32(start.To4())
	endInt := binary.BigEndian.Uint32(end.To4())

	for i := startInt; i <= endInt; i++ {
		ip := make(net.IP, 4)
		binary.BigEndian.PutUint32(ip, i)

		if subnet.Contains(ip) {
			pool = append(pool, ip)
		}
	}

	return pool
}
