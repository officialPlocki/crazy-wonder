// Package session - health monitoring component
package session

import (
	"context"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/health"
	"github.com/officialPlocki/crazy-wonder/pkg/logging"
	"github.com/officialPlocki/crazy-wonder/pkg/protocol"
)

// HealthMonitor manages health checking for a session.
type HealthMonitor struct {
	session  *Session
	interval time.Duration
	monitor  *health.HealthMonitor
	ctx      context.Context
	cancel   context.CancelFunc
	logger   *logging.Logger
}

// NewHealthMonitor creates a new health monitor for a session.
func NewHealthMonitor(session *Session, interval time.Duration) *HealthMonitor {
	ctx, cancel := context.WithCancel(context.Background())

	return &HealthMonitor{
		session:  session,
		interval: interval,
		monitor:  health.NewHealthMonitor(),
		ctx:      ctx,
		cancel:   cancel,
		logger:   logging.New("health").WithField("session_id", string(rune(session.ID))),
	}
}

// Start starts the health monitoring.
func (hm *HealthMonitor) Start() {
	// Register all links
	for _, link := range hm.session.Links {
		hm.monitor.RegisterLink(link.ID)
	}

	// Start probe sender
	go hm.probeSender()

	hm.logger.Info("Health monitoring started with interval %v", hm.interval)
}

// Stop stops the health monitoring.
func (hm *HealthMonitor) Stop() {
	hm.logger.Info("Stopping health monitoring")
	hm.cancel()
}

// probeSender sends periodic health probes on all links.
func (hm *HealthMonitor) probeSender() {
	ticker := time.NewTicker(hm.interval)
	defer ticker.Stop()

	for {
		select {
		case <-hm.ctx.Done():
			return
		case <-ticker.C:
			hm.sendProbes()
		}
	}
}

// sendProbes sends a probe on each link.
func (hm *HealthMonitor) sendProbes() {
	for _, link := range hm.session.Links {
		// Get link health tracker
		lh := hm.monitor.GetLinkHealth(link.ID)
		if lh == nil {
			continue
		}

		// Record probe send
		lh.RecordProbe()

		// Create heartbeat frame
		seqNum := hm.session.sendSeqNum.Add(1) - 1
		frame := protocol.NewHeartbeatFrame(hm.session.ID, parseUint16(link.ID), seqNum)

		// Marshal and send
		data, err := frame.MarshalBinary()
		if err != nil {
			hm.logger.Error("Failed to marshal heartbeat: %v", err)
			continue
		}

		err = link.Send(data)
		if err != nil {
			hm.logger.Warn("Failed to send heartbeat on link %s: %v", link.ID, err)
		}
	}
}

// RecordProbeResponse records a probe response from a link.
func (hm *HealthMonitor) RecordProbeResponse(linkID string, sentTime time.Time) {
	lh := hm.monitor.GetLinkHealth(linkID)
	if lh != nil {
		lh.RecordResponse(sentTime)
	}
}

// GetStats returns health statistics for all links.
func (hm *HealthMonitor) GetStats() []health.HealthStats {
	return hm.monitor.GetAllStats()
}
