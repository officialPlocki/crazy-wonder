// Package transport provides abstractions for multi-WAN links.
package transport

import (
	"fmt"
	"net"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/logging"
)

// LinkConfig holds configuration for a single WAN link.
type LinkConfig struct {
	// ID is a unique identifier for this link
	ID string
	// LocalAddr is the local bind address (optional)
	LocalAddr string
	// RemoteAddr is the remote address to connect to
	RemoteAddr string
	// Weight is the load-balancing weight (default: 1)
	Weight int
}

// Link represents a single WAN connection.
type Link struct {
	// ID uniquely identifies this link
	ID string
	// LocalAddr is the local address
	LocalAddr *net.UDPAddr
	// RemoteAddr is the remote address
	RemoteAddr *net.UDPAddr
	// Conn is the UDP connection
	Conn *net.UDPConn
	// Weight for load balancing
	Weight int

	logger *logging.Logger
}

// NewLink creates a new UDP-based link.
func NewLink(config LinkConfig) (*Link, error) {
	logger := logging.New("transport").WithField("link", config.ID)

	// Parse remote address
	remoteAddr, err := net.ResolveUDPAddr("udp", config.RemoteAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve remote address: %w", err)
	}

	// Parse local address if specified
	var localAddr *net.UDPAddr
	if config.LocalAddr != "" {
		localAddr, err = net.ResolveUDPAddr("udp", config.LocalAddr)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve local address: %w", err)
		}
	} else {
		localAddr = &net.UDPAddr{IP: net.IPv4zero, Port: 0}
	}

	// Create UDP connection
	conn, err := net.DialUDP("udp", localAddr, remoteAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to create UDP connection: %w", err)
	}

	// Set buffer sizes for better performance
	conn.SetReadBuffer(4 * 1024 * 1024)  // 4MB
	conn.SetWriteBuffer(4 * 1024 * 1024) // 4MB

	weight := config.Weight
	if weight <= 0 {
		weight = 1
	}

	link := &Link{
		ID:         config.ID,
		LocalAddr:  conn.LocalAddr().(*net.UDPAddr),
		RemoteAddr: remoteAddr,
		Conn:       conn,
		Weight:     weight,
		logger:     logger,
	}

	logger.Info("Link created: local=%s remote=%s weight=%d", localAddr, remoteAddr, weight)

	return link, nil
}

// Send sends data over the link.
func (l *Link) Send(data []byte) error {
	l.Conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := l.Conn.Write(data)
	if err != nil {
		return fmt.Errorf("failed to send data: %w", err)
	}
	return nil
}

// Receive receives data from the link.
func (l *Link) Receive(buf []byte) (int, error) {
	l.Conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	n, err := l.Conn.Read(buf)
	if err != nil {
		// Check if it's a timeout
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			return 0, netErr
		}
		return 0, fmt.Errorf("failed to receive data: %w", err)
	}
	return n, nil
}

// Close closes the link.
func (l *Link) Close() error {
	l.logger.Info("Closing link")
	return l.Conn.Close()
}

// Listener represents a server-side UDP listener.
type Listener struct {
	// Addr is the listening address
	Addr *net.UDPAddr
	// Conn is the UDP connection
	Conn *net.UDPConn

	logger *logging.Logger
}

// NewListener creates a new UDP listener.
func NewListener(addr string) (*Listener, error) {
	logger := logging.New("transport").WithField("listener", addr)

	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve address: %w", err)
	}

	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on UDP: %w", err)
	}

	// Set buffer sizes
	conn.SetReadBuffer(4 * 1024 * 1024)  // 4MB
	conn.SetWriteBuffer(4 * 1024 * 1024) // 4MB

	listener := &Listener{
		Addr:   udpAddr,
		Conn:   conn,
		logger: logger,
	}

	logger.Info("Listener created on %s", udpAddr)

	return listener, nil
}

// ReceiveFrom receives data and returns the sender's address.
func (l *Listener) ReceiveFrom(buf []byte) (int, *net.UDPAddr, error) {
	n, addr, err := l.Conn.ReadFromUDP(buf)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to receive: %w", err)
	}
	return n, addr, nil
}

// SendTo sends data to a specific address.
func (l *Listener) SendTo(data []byte, addr *net.UDPAddr) error {
	_, err := l.Conn.WriteToUDP(data, addr)
	if err != nil {
		return fmt.Errorf("failed to send: %w", err)
	}
	return nil
}

// Close closes the listener.
func (l *Listener) Close() error {
	l.logger.Info("Closing listener")
	return l.Conn.Close()
}
