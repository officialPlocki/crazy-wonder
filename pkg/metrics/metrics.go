// Package metrics provides a simple metrics collection and HTTP exposition.
package metrics

import (
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/logging"
)

// Metrics holds all collected metrics.
type Metrics struct {
	mu sync.RWMutex

	// Packet counters
	PacketsSentPerLink     map[string]*atomic.Uint64
	PacketsReceivedPerLink map[string]*atomic.Uint64
	BytesSentPerLink       map[string]*atomic.Uint64
	BytesReceivedPerLink   map[string]*atomic.Uint64

	// Session counters
	ActiveSessions atomic.Uint64

	// Reordering stats
	PacketsReordered atomic.Uint64
	PacketsDropped   atomic.Uint64

	// Link health metrics
	LinkRTT  map[string]*atomic.Int64 // RTT in microseconds
	LinkLoss map[string]*atomic.Uint64

	// Start time
	StartTime time.Time

	logger *logging.Logger
}

var (
	globalMetrics *Metrics
	metricsMu     sync.RWMutex
)

// Init initializes the global metrics instance.
func Init() {
	metricsMu.Lock()
	defer metricsMu.Unlock()

	globalMetrics = &Metrics{
		PacketsSentPerLink:     make(map[string]*atomic.Uint64),
		PacketsReceivedPerLink: make(map[string]*atomic.Uint64),
		BytesSentPerLink:       make(map[string]*atomic.Uint64),
		BytesReceivedPerLink:   make(map[string]*atomic.Uint64),
		LinkRTT:                make(map[string]*atomic.Int64),
		LinkLoss:               make(map[string]*atomic.Uint64),
		StartTime:              time.Now(),
		logger:                 logging.New("metrics"),
	}
}

// Get returns the global metrics instance.
func Get() *Metrics {
	metricsMu.RLock()
	defer metricsMu.RUnlock()
	return globalMetrics
}

// RegisterLink registers a new link for metrics tracking.
func (m *Metrics) RegisterLink(linkID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.PacketsSentPerLink[linkID]; !exists {
		m.PacketsSentPerLink[linkID] = &atomic.Uint64{}
		m.PacketsReceivedPerLink[linkID] = &atomic.Uint64{}
		m.BytesSentPerLink[linkID] = &atomic.Uint64{}
		m.BytesReceivedPerLink[linkID] = &atomic.Uint64{}
		m.LinkRTT[linkID] = &atomic.Int64{}
		m.LinkLoss[linkID] = &atomic.Uint64{}
	}
}

// RecordPacketSent records a packet sent on a specific link.
func (m *Metrics) RecordPacketSent(linkID string, bytes uint64) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if counter, exists := m.PacketsSentPerLink[linkID]; exists {
		counter.Add(1)
		m.BytesSentPerLink[linkID].Add(bytes)
	}
}

// RecordPacketReceived records a packet received on a specific link.
func (m *Metrics) RecordPacketReceived(linkID string, bytes uint64) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if counter, exists := m.PacketsReceivedPerLink[linkID]; exists {
		counter.Add(1)
		m.BytesReceivedPerLink[linkID].Add(bytes)
	}
}

// RecordReorder records a packet reordering event.
func (m *Metrics) RecordReorder() {
	m.PacketsReordered.Add(1)
}

// RecordDrop records a packet drop.
func (m *Metrics) RecordDrop() {
	m.PacketsDropped.Add(1)
}

// UpdateLinkRTT updates the RTT for a specific link (in microseconds).
func (m *Metrics) UpdateLinkRTT(linkID string, rttMicros int64) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if rtt, exists := m.LinkRTT[linkID]; exists {
		rtt.Store(rttMicros)
	}
}

// UpdateLinkLoss updates the loss count for a specific link.
func (m *Metrics) UpdateLinkLoss(linkID string, loss uint64) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if lossCounter, exists := m.LinkLoss[linkID]; exists {
		lossCounter.Store(loss)
	}
}

// SetActiveSessions sets the number of active sessions.
func (m *Metrics) SetActiveSessions(count uint64) {
	m.ActiveSessions.Store(count)
}

// ServeHTTP handles HTTP requests for metrics exposition.
func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	fmt.Fprintf(w, "# HELP mwbond_uptime_seconds Uptime in seconds\n")
	fmt.Fprintf(w, "# TYPE mwbond_uptime_seconds gauge\n")
	fmt.Fprintf(w, "mwbond_uptime_seconds %d\n", int64(time.Since(m.StartTime).Seconds()))

	fmt.Fprintf(w, "\n# HELP mwbond_active_sessions Number of active sessions\n")
	fmt.Fprintf(w, "# TYPE mwbond_active_sessions gauge\n")
	fmt.Fprintf(w, "mwbond_active_sessions %d\n", m.ActiveSessions.Load())

	fmt.Fprintf(w, "\n# HELP mwbond_packets_sent_total Total packets sent per link\n")
	fmt.Fprintf(w, "# TYPE mwbond_packets_sent_total counter\n")
	for linkID, counter := range m.PacketsSentPerLink {
		fmt.Fprintf(w, "mwbond_packets_sent_total{link=\"%s\"} %d\n", linkID, counter.Load())
	}

	fmt.Fprintf(w, "\n# HELP mwbond_packets_received_total Total packets received per link\n")
	fmt.Fprintf(w, "# TYPE mwbond_packets_received_total counter\n")
	for linkID, counter := range m.PacketsReceivedPerLink {
		fmt.Fprintf(w, "mwbond_packets_received_total{link=\"%s\"} %d\n", linkID, counter.Load())
	}

	fmt.Fprintf(w, "\n# HELP mwbond_bytes_sent_total Total bytes sent per link\n")
	fmt.Fprintf(w, "# TYPE mwbond_bytes_sent_total counter\n")
	for linkID, counter := range m.BytesSentPerLink {
		fmt.Fprintf(w, "mwbond_bytes_sent_total{link=\"%s\"} %d\n", linkID, counter.Load())
	}

	fmt.Fprintf(w, "\n# HELP mwbond_bytes_received_total Total bytes received per link\n")
	fmt.Fprintf(w, "# TYPE mwbond_bytes_received_total counter\n")
	for linkID, counter := range m.BytesReceivedPerLink {
		fmt.Fprintf(w, "mwbond_bytes_received_total{link=\"%s\"} %d\n", linkID, counter.Load())
	}

	fmt.Fprintf(w, "\n# HELP mwbond_packets_reordered_total Total packets reordered\n")
	fmt.Fprintf(w, "# TYPE mwbond_packets_reordered_total counter\n")
	fmt.Fprintf(w, "mwbond_packets_reordered_total %d\n", m.PacketsReordered.Load())

	fmt.Fprintf(w, "\n# HELP mwbond_packets_dropped_total Total packets dropped\n")
	fmt.Fprintf(w, "# TYPE mwbond_packets_dropped_total counter\n")
	fmt.Fprintf(w, "mwbond_packets_dropped_total %d\n", m.PacketsDropped.Load())

	fmt.Fprintf(w, "\n# HELP mwbond_link_rtt_microseconds Link RTT in microseconds\n")
	fmt.Fprintf(w, "# TYPE mwbond_link_rtt_microseconds gauge\n")
	for linkID, rtt := range m.LinkRTT {
		fmt.Fprintf(w, "mwbond_link_rtt_microseconds{link=\"%s\"} %d\n", linkID, rtt.Load())
	}

	fmt.Fprintf(w, "\n# HELP mwbond_link_loss_total Link packet loss\n")
	fmt.Fprintf(w, "# TYPE mwbond_link_loss_total counter\n")
	for linkID, loss := range m.LinkLoss {
		fmt.Fprintf(w, "mwbond_link_loss_total{link=\"%s\"} %d\n", linkID, loss.Load())
	}
}

// StartServer starts the metrics HTTP server.
func StartServer(addr string) error {
	metricsMu.RLock()
	m := globalMetrics
	metricsMu.RUnlock()

	if m == nil {
		return fmt.Errorf("metrics not initialized")
	}

	m.logger.Info("Starting metrics server on %s", addr)

	http.Handle("/metrics", m)
	go func() {
		if err := http.ListenAndServe(addr, nil); err != nil {
			m.logger.Error("Metrics server error: %v", err)
		}
	}()

	return nil
}
