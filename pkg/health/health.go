// Package health provides health checking and monitoring for WAN links.
package health

import (
	"sync"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/logging"
	"github.com/officialPlocki/crazy-wonder/pkg/metrics"
)

// LinkHealth tracks health metrics for a single link.
type LinkHealth struct {
	LinkID string

	mu sync.RWMutex

	// RTT statistics
	lastRTT       time.Duration
	avgRTT        time.Duration
	minRTT        time.Duration
	maxRTT        time.Duration
	rttSamples    int
	rttSum        time.Duration

	// Packet loss
	sentProbes     uint64
	receivedProbes uint64

	// Last activity
	lastSent     time.Time
	lastReceived time.Time

	// Health status
	healthy bool
}

// NewLinkHealth creates a new link health tracker.
func NewLinkHealth(linkID string) *LinkHealth {
	return &LinkHealth{
		LinkID:  linkID,
		minRTT:  time.Hour, // Initialize to a large value
		healthy: true,
	}
}

// RecordProbe records a sent probe.
func (lh *LinkHealth) RecordProbe() {
	lh.mu.Lock()
	defer lh.mu.Unlock()

	lh.sentProbes++
	lh.lastSent = time.Now()
}

// RecordResponse records a probe response and calculates RTT.
func (lh *LinkHealth) RecordResponse(sentTime time.Time) {
	lh.mu.Lock()
	defer lh.mu.Unlock()

	lh.receivedProbes++
	lh.lastReceived = time.Now()

	// Calculate RTT
	rtt := time.Since(sentTime)
	lh.lastRTT = rtt

	// Update statistics
	lh.rttSum += rtt
	lh.rttSamples++
	lh.avgRTT = lh.rttSum / time.Duration(lh.rttSamples)

	if rtt < lh.minRTT {
		lh.minRTT = rtt
	}
	if rtt > lh.maxRTT {
		lh.maxRTT = rtt
	}

	// Update metrics
	m := metrics.Get()
	if m != nil {
		m.UpdateLinkRTT(lh.LinkID, rtt.Microseconds())
	}

	// Update health status
	lh.updateHealthStatus()
}

// updateHealthStatus updates the health status based on metrics.
func (lh *LinkHealth) updateHealthStatus() {
	// Simple heuristic: healthy if loss < 10% and RTT < 500ms
	var lossRate float64
	if lh.sentProbes > 0 {
		lossRate = float64(lh.sentProbes-lh.receivedProbes) / float64(lh.sentProbes)
	}

	lh.healthy = lossRate < 0.1 && lh.avgRTT < 500*time.Millisecond

	// Update metrics
	m := metrics.Get()
	if m != nil {
		loss := lh.sentProbes - lh.receivedProbes
		m.UpdateLinkLoss(lh.LinkID, loss)
	}
}

// GetStats returns current health statistics.
func (lh *LinkHealth) GetStats() HealthStats {
	lh.mu.RLock()
	defer lh.mu.RUnlock()

	var lossRate float64
	if lh.sentProbes > 0 {
		lossRate = float64(lh.sentProbes-lh.receivedProbes) / float64(lh.sentProbes)
	}

	return HealthStats{
		LinkID:         lh.LinkID,
		Healthy:        lh.healthy,
		LastRTT:        lh.lastRTT,
		AvgRTT:         lh.avgRTT,
		MinRTT:         lh.minRTT,
		MaxRTT:         lh.maxRTT,
		LossRate:       lossRate,
		SentProbes:     lh.sentProbes,
		ReceivedProbes: lh.receivedProbes,
		LastSent:       lh.lastSent,
		LastReceived:   lh.lastReceived,
	}
}

// IsHealthy returns whether the link is considered healthy.
func (lh *LinkHealth) IsHealthy() bool {
	lh.mu.RLock()
	defer lh.mu.RUnlock()
	return lh.healthy
}

// HealthStats represents health statistics for a link.
type HealthStats struct {
	LinkID         string
	Healthy        bool
	LastRTT        time.Duration
	AvgRTT         time.Duration
	MinRTT         time.Duration
	MaxRTT         time.Duration
	LossRate       float64
	SentProbes     uint64
	ReceivedProbes uint64
	LastSent       time.Time
	LastReceived   time.Time
}

// HealthMonitor manages health checking for multiple links.
type HealthMonitor struct {
	links  map[string]*LinkHealth
	mu     sync.RWMutex
	logger *logging.Logger
}

// NewHealthMonitor creates a new health monitor.
func NewHealthMonitor() *HealthMonitor {
	return &HealthMonitor{
		links:  make(map[string]*LinkHealth),
		logger: logging.New("health"),
	}
}

// RegisterLink registers a link for health monitoring.
func (hm *HealthMonitor) RegisterLink(linkID string) *LinkHealth {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	if lh, exists := hm.links[linkID]; exists {
		return lh
	}

	lh := NewLinkHealth(linkID)
	hm.links[linkID] = lh
	hm.logger.Info("Registered link for health monitoring: %s", linkID)

	return lh
}

// GetLinkHealth returns the health tracker for a specific link.
func (hm *HealthMonitor) GetLinkHealth(linkID string) *LinkHealth {
	hm.mu.RLock()
	defer hm.mu.RUnlock()
	return hm.links[linkID]
}

// GetAllStats returns health statistics for all links.
func (hm *HealthMonitor) GetAllStats() []HealthStats {
	hm.mu.RLock()
	defer hm.mu.RUnlock()

	stats := make([]HealthStats, 0, len(hm.links))
	for _, lh := range hm.links {
		stats = append(stats, lh.GetStats())
	}

	return stats
}
