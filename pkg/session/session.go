// Package session manages bonded tunnel sessions between client and server.
package session

import (
	"context"
	"fmt"
	"math/rand"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/crypto"
	"github.com/officialPlocki/crazy-wonder/pkg/logging"
	"github.com/officialPlocki/crazy-wonder/pkg/metrics"
	"github.com/officialPlocki/crazy-wonder/pkg/protocol"
	"github.com/officialPlocki/crazy-wonder/pkg/transport"
	"github.com/officialPlocki/crazy-wonder/pkg/tun"
)

// Session represents a bonded tunnel session.
type Session struct {
	// ID uniquely identifies this session
	ID uint32

	// Links are the WAN links for this session
	Links []*transport.Link

	// Tun is the TUN device
	Tun *tun.TunDevice

	// Sequence number for sending
	sendSeqNum atomic.Uint64

	// Reorder buffer for receiving
	recvBuffer *protocol.ReorderBuffer

	// Encryptor for payload encryption
	encryptor *crypto.Encryptor

	// Health monitor
	healthMonitor *HealthMonitor

	// Context for cancellation
	ctx    context.Context
	cancel context.CancelFunc

	// Link selection
	linkMu       sync.RWMutex
	currentLink  int
	linkSelector LinkSelector

	logger *logging.Logger
}

// SessionConfig holds configuration for creating a session.
type SessionConfig struct {
	SessionID          uint32
	Links              []*transport.Link
	Tun                *tun.TunDevice
	Encryptor          *crypto.Encryptor
	HealthCheckEnabled bool
	HealthCheckInterval time.Duration
}

// NewSession creates a new session.
func NewSession(config SessionConfig) *Session {
	ctx, cancel := context.WithCancel(context.Background())

	session := &Session{
		ID:           config.SessionID,
		Links:        config.Links,
		Tun:          config.Tun,
		recvBuffer:   protocol.NewReorderBuffer(0, 1000),
		encryptor:    config.Encryptor,
		ctx:          ctx,
		cancel:       cancel,
		linkSelector: NewRoundRobinSelector(),
		logger:       logging.New("session").WithField("session_id", fmt.Sprintf("%d", config.SessionID)),
	}

	// Initialize health monitoring
	if config.HealthCheckEnabled {
		session.healthMonitor = NewHealthMonitor(session, config.HealthCheckInterval)
	}

	// Register links in metrics
	m := metrics.Get()
	if m != nil {
		for _, link := range config.Links {
			m.RegisterLink(link.ID)
		}
	}

	session.logger.Info("Session created with %d links", len(config.Links))

	return session
}

// Start starts the session processing.
func (s *Session) Start() error {
	s.logger.Info("Starting session")

	// Update metrics
	m := metrics.Get()
	if m != nil {
		m.SetActiveSessions(1)
	}

	// Start health monitor if enabled
	if s.healthMonitor != nil {
		s.healthMonitor.Start()
	}

	// Start goroutines
	var wg sync.WaitGroup

	// TUN reader: read from TUN and send over links
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.tunReader()
	}()

	// Link receivers: receive from each link
	for _, link := range s.Links {
		wg.Add(1)
		link := link // Capture for goroutine
		go func() {
			defer wg.Done()
			s.linkReceiver(link)
		}()
	}

	// Wait in a separate goroutine
	go func() {
		wg.Wait()
		s.logger.Info("Session stopped")
	}()

	return nil
}

// Stop stops the session.
func (s *Session) Stop() {
	s.logger.Info("Stopping session")
	s.cancel()

	// Stop health monitor
	if s.healthMonitor != nil {
		s.healthMonitor.Stop()
	}

	// Close links
	for _, link := range s.Links {
		link.Close()
	}

	// Update metrics
	m := metrics.Get()
	if m != nil {
		m.SetActiveSessions(0)
	}
}

// tunReader reads packets from TUN and sends them over links.
func (s *Session) tunReader() {
	buf := make([]byte, 65535)

	for {
		select {
		case <-s.ctx.Done():
			return
		default:
		}

		// Read from TUN
		n, err := s.Tun.ReadPacket(buf)
		if err != nil {
			s.logger.Error("Failed to read from TUN: %v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Get packet data
		packet := make([]byte, n)
		copy(packet, buf[:n])

		// Encrypt if enabled
		if s.encryptor.IsEnabled() {
			encrypted, err := s.encryptor.Encrypt(packet)
			if err != nil {
				s.logger.Error("Failed to encrypt packet: %v", err)
				continue
			}
			packet = encrypted
		}

		// Select link
		link := s.selectLink()
		if link == nil {
			s.logger.Warn("No available links")
			continue
		}

		// Create frame
		seqNum := s.sendSeqNum.Add(1) - 1
		frame := protocol.NewDataFrame(s.ID, parseUint16(link.ID), seqNum, packet)

		if s.encryptor.IsEnabled() {
			frame.Flags |= protocol.FlagEncrypted
		}

		// Marshal frame
		data, err := frame.MarshalBinary()
		if err != nil {
			s.logger.Error("Failed to marshal frame: %v", err)
			continue
		}

		// Send over link
		err = link.Send(data)
		if err != nil {
			s.logger.Warn("Failed to send on link %s: %v", link.ID, err)
			continue
		}

		// Update metrics
		m := metrics.Get()
		if m != nil {
			m.RecordPacketSent(link.ID, uint64(len(data)))
		}
	}
}

// linkReceiver receives packets from a specific link.
func (s *Session) linkReceiver(link *transport.Link) {
	buf := make([]byte, 65535)

	for {
		select {
		case <-s.ctx.Done():
			return
		default:
		}

		// Receive from link
		n, err := link.Receive(buf)
		if err != nil {
			// Check for timeout
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			s.logger.Error("Failed to receive from link %s: %v", link.ID, err)
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Update metrics
		m := metrics.Get()
		if m != nil {
			m.RecordPacketReceived(link.ID, uint64(n))
		}

		// Parse frame
		var frame protocol.Frame
		if err := frame.UnmarshalBinary(buf[:n]); err != nil {
			s.logger.Warn("Failed to parse frame: %v", err)
			continue
		}

		// Handle different frame types
		if frame.IsHeartbeat() {
			s.handleHeartbeat(&frame, link)
		} else if frame.IsData() {
			s.handleDataFrame(&frame)
		}
	}
}

// handleHeartbeat handles a heartbeat frame.
func (s *Session) handleHeartbeat(frame *protocol.Frame, link *transport.Link) {
	// Record probe response for health monitoring
	if s.healthMonitor != nil {
		sentTime := time.UnixMicro(frame.Timestamp)
		s.healthMonitor.RecordProbeResponse(link.ID, sentTime)
	}
}

// handleDataFrame handles a data frame.
func (s *Session) handleDataFrame(frame *protocol.Frame) {
	// Insert into reorder buffer
	deliverable := s.recvBuffer.Insert(frame)

	// Record reordering if any
	m := metrics.Get()
	if len(deliverable) == 0 && frame.SequenceNumber > s.recvBuffer.NextExpected() {
		if m != nil {
			m.RecordReorder()
		}
	}

	// Process deliverable frames
	for _, f := range deliverable {
		payload := f.Payload

		// Decrypt if encrypted
		if f.IsEncrypted() && s.encryptor.IsEnabled() {
			decrypted, err := s.encryptor.Decrypt(payload)
			if err != nil {
				s.logger.Error("Failed to decrypt payload: %v", err)
				continue
			}
			payload = decrypted
		}

		// Write to TUN
		_, err := s.Tun.WritePacket(payload)
		if err != nil {
			s.logger.Error("Failed to write to TUN: %v", err)
		}
	}

	// Periodically flush old frames from reorder buffer
	if rand.Intn(100) == 0 {
		flushed := s.recvBuffer.Flush(500 * time.Millisecond)
		for _, f := range flushed {
			s.logger.Warn("Flushed old frame: seq=%d", f.SequenceNumber)
			if m != nil {
				m.RecordDrop()
			}
		}
	}
}

// selectLink selects a link for sending.
func (s *Session) selectLink() *transport.Link {
	s.linkMu.RLock()
	defer s.linkMu.RUnlock()

	if len(s.Links) == 0 {
		return nil
	}

	return s.linkSelector.Select(s.Links)
}

// LinkSelector defines an interface for link selection strategies.
type LinkSelector interface {
	Select(links []*transport.Link) *transport.Link
}

// RoundRobinSelector implements round-robin link selection.
type RoundRobinSelector struct {
	current atomic.Uint64
}

// NewRoundRobinSelector creates a new round-robin selector.
func NewRoundRobinSelector() *RoundRobinSelector {
	return &RoundRobinSelector{}
}

// Select selects the next link in round-robin fashion.
func (rr *RoundRobinSelector) Select(links []*transport.Link) *transport.Link {
	if len(links) == 0 {
		return nil
	}

	idx := rr.current.Add(1) - 1
	return links[idx%uint64(len(links))]
}

// parseUint16 parses a uint16 from a string link ID.
func parseUint16(s string) uint16 {
	// Simple hash function for link ID
	var h uint16
	for i := 0; i < len(s); i++ {
		h = h*31 + uint16(s[i])
	}
	return h
}
