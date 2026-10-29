// Package config handles configuration loading and validation for both client and server.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// ServerConfig represents the server-side configuration.
type ServerConfig struct {
	// ListenAddresses is the list of addresses/ports for WAN input
	ListenAddresses []string `yaml:"listen_addresses"`

	// TunInterfaceName is the name for the TUN interface
	TunInterfaceName string `yaml:"tun_interface_name"`

	// TunCIDR is the CIDR for the TUN side
	TunCIDR string `yaml:"tun_cidr"`

	// TunMTU is the MTU for the TUN interface
	TunMTU int `yaml:"tun_mtu"`

	// Encryption contains encryption settings
	Encryption EncryptionConfig `yaml:"encryption"`

	// Dhcp contains DHCP server settings
	Dhcp DhcpConfig `yaml:"dhcp"`

	// Metrics contains metrics server settings
	Metrics MetricsConfig `yaml:"metrics"`

	// Control contains control-plane API settings
	Control ControlConfig `yaml:"control"`

	// LogLevel sets the logging level
	LogLevel string `yaml:"log_level"`

	// SessionTimeout is the timeout for inactive sessions in seconds
	SessionTimeout int `yaml:"session_timeout"`

	// Health contains health check settings
	Health HealthConfig `yaml:"health"`

	// PortForwarding contains port forwarding settings
	PortForwarding PortForwardingConfig `yaml:"port_forwarding"`

	// Auth contains authentication settings
	Auth AuthConfig `yaml:"auth"`

	// Transport contains transport protocol settings
	Transport TransportConfig `yaml:"transport"`
}

// ClientConfig represents the client-side configuration.
type ClientConfig struct {
	// ClientID is the unique identifier for this client
	ClientID string `yaml:"client_id"`

	// ServerEndpoints is the list of server addresses/ports to connect to
	ServerEndpoints []string `yaml:"server_endpoints"`

	// LocalBindAddresses are optional local addresses or interfaces for each WAN uplink
	LocalBindAddresses []string `yaml:"local_bind_addresses"`

	// TunInterfaceName is the name for the TUN interface
	TunInterfaceName string `yaml:"tun_interface_name"`

	// TunCIDR is the CIDR for the TUN side
	TunCIDR string `yaml:"tun_cidr"`

	// TunMTU is the MTU for the TUN interface
	TunMTU int `yaml:"tun_mtu"`

	// Encryption contains encryption settings
	Encryption EncryptionConfig `yaml:"encryption"`

	// Metrics contains metrics server settings
	Metrics MetricsConfig `yaml:"metrics"`

	// Control contains control-plane API settings
	Control ControlConfig `yaml:"control"`

	// LogLevel sets the logging level
	LogLevel string `yaml:"log_level"`

	// ReconnectInterval is the interval to retry failed links in seconds
	ReconnectInterval int `yaml:"reconnect_interval"`

	// HealthCheckInterval is the interval for sending health check probes in seconds
	HealthCheckInterval int `yaml:"health_check_interval"`

	// Health contains health check settings
	Health HealthConfig `yaml:"health"`

	// Auth contains authentication settings
	Auth AuthConfig `yaml:"auth"`

	// Transport contains transport protocol settings
	Transport TransportConfig `yaml:"transport"`
}

// EncryptionConfig contains encryption settings.
type EncryptionConfig struct {
	// Enabled indicates whether encryption is enabled
	Enabled bool `yaml:"enabled"`

	// Key is the pre-shared key for encryption (base64 encoded)
	Key string `yaml:"key"`

	// Cipher is the cipher to use (e.g., "aes-gcm")
	Cipher string `yaml:"cipher"`
}

// DhcpConfig contains DHCP server settings.
type DhcpConfig struct {
	// Enabled indicates whether DHCP server is enabled
	Enabled bool `yaml:"enabled"`

	// Interface is the interface to listen on
	Interface string `yaml:"interface"`

	// Subnet is the subnet to serve (e.g., "10.20.0.0/24")
	Subnet string `yaml:"subnet"`

	// RangeStart is the start of the IP range to assign
	RangeStart string `yaml:"range_start"`

	// RangeEnd is the end of the IP range to assign
	RangeEnd string `yaml:"range_end"`

	// Gateway is the gateway/router address
	Gateway string `yaml:"gateway"`

	// DNS is the list of DNS servers
	DNS []string `yaml:"dns"`

	// LeaseTime is the lease time in seconds
	LeaseTime int `yaml:"lease_time"`
}

// MetricsConfig contains metrics server settings.
type MetricsConfig struct {
	// Enabled indicates whether metrics server is enabled
	Enabled bool `yaml:"enabled"`

	// ListenAddress is the address to listen on
	ListenAddress string `yaml:"listen_address"`
}

// ControlConfig contains control-plane API settings.
type ControlConfig struct {
	// Enabled indicates whether control-plane API is enabled
	Enabled bool `yaml:"enabled"`

	// ListenAddress is the address to listen on (HTTP) or path (Unix socket)
	ListenAddress string `yaml:"listen_address"`

	// Type is the type of control API ("http" or "unix")
	Type string `yaml:"type"`
}

// HealthConfig contains health check settings.
type HealthConfig struct {
	// ProbeIntervalSeconds is how often to send probes per link
	ProbeIntervalSeconds int `yaml:"probe_interval_seconds"`

	// ProbeSizeBytes is the payload size for throughput/latency measurement
	ProbeSizeBytes int `yaml:"probe_size_bytes"`

	// LossThresholdPercent is the loss threshold for marking a link as unhealthy
	LossThresholdPercent float64 `yaml:"loss_threshold_percent"`

	// LatencyThresholdMs is the latency threshold for marking a link as unhealthy
	LatencyThresholdMs int `yaml:"latency_threshold_ms"`
}

// PortForwardingConfig contains port forwarding settings.
type PortForwardingConfig struct {
	// Enabled indicates whether port forwarding is enabled
	Enabled bool `yaml:"enabled"`

	// Rules is the list of port forwarding rules
	Rules []PortForwardRule `yaml:"rules"`
}

// PortForwardRule represents a single port forwarding rule.
type PortForwardRule struct {
	// Protocol is "tcp" or "udp"
	Protocol string `yaml:"protocol"`

	// ListenPort is the port on the server's public IP
	ListenPort int `yaml:"listen_port"`

	// TargetClientID is which client/session this forward belongs to
	TargetClientID string `yaml:"target_client_id"`

	// TargetIP is the IP address in the client LAN (behind the tunnel)
	TargetIP string `yaml:"target_ip"`

	// TargetPort is the target port in client LAN
	TargetPort int `yaml:"target_port"`
}

// AuthConfig contains authentication settings.
type AuthConfig struct {
	// Enabled indicates whether authentication is enabled
	Enabled bool `yaml:"enabled"`

	// PrivateKey is the path to the private key file
	PrivateKey string `yaml:"private_key"`

	// AuthorizedKeys is the path to the authorized keys file (server only)
	AuthorizedKeys string `yaml:"authorized_keys"`
}

// TransportConfig contains transport protocol settings.
type TransportConfig struct {
	// Protocol is the default transport protocol (udp, tcp, quic)
	Protocol string `yaml:"protocol"`

	// Protocols is a list of enabled protocols per endpoint
	Protocols []string `yaml:"protocols"`

	// TCPKeepAlive enables TCP keepalive (seconds, 0 to disable)
	TCPKeepAlive int `yaml:"tcp_keepalive"`

	// TCPNoDelay enables TCP_NODELAY for lower latency
	TCPNoDelay bool `yaml:"tcp_nodelay"`
}

// LoadServerConfig loads server configuration from a YAML file.
func LoadServerConfig(path string) (*ServerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config ServerConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Set defaults
	if config.TunMTU == 0 {
		config.TunMTU = 1400
	}
	if config.LogLevel == "" {
		config.LogLevel = "info"
	}
	if config.SessionTimeout == 0 {
		config.SessionTimeout = 300 // 5 minutes
	}

	// Validate
	if len(config.ListenAddresses) == 0 {
		return nil, fmt.Errorf("at least one listen address must be specified")
	}
	if config.TunInterfaceName == "" {
		return nil, fmt.Errorf("tun_interface_name must be specified")
	}
	if config.TunCIDR == "" {
		return nil, fmt.Errorf("tun_cidr must be specified")
	}

	return &config, nil
}

// LoadClientConfig loads client configuration from a YAML file.
func LoadClientConfig(path string) (*ClientConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config ClientConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Set defaults
	if config.TunMTU == 0 {
		config.TunMTU = 1400
	}
	if config.LogLevel == "" {
		config.LogLevel = "info"
	}
	if config.ReconnectInterval == 0 {
		config.ReconnectInterval = 10 // 10 seconds
	}
	if config.HealthCheckInterval == 0 {
		config.HealthCheckInterval = 5 // 5 seconds
	}

	// Validate
	if config.ClientID == "" {
		return nil, fmt.Errorf("client_id must be specified")
	}
	if len(config.ServerEndpoints) == 0 {
		return nil, fmt.Errorf("at least one server endpoint must be specified")
	}
	if config.TunInterfaceName == "" {
		return nil, fmt.Errorf("tun_interface_name must be specified")
	}
	if config.TunCIDR == "" {
		return nil, fmt.Errorf("tun_cidr must be specified")
	}

	return &config, nil
}
