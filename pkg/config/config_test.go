package config

import (
	"os"
	"testing"
)

func TestLoadServerConfig(t *testing.T) {
	// Create a temporary config file
	configData := `
listen_addresses:
  - "0.0.0.0:40000"
  - "0.0.0.0:40001"

tun_interface_name: "bond0"
tun_cidr: "10.10.0.1/24"
tun_mtu: 1400

encryption:
  enabled: true
  key: "test-key"
  cipher: "aes-gcm"

log_level: "info"
`

	tmpFile, err := os.CreateTemp("", "server-config-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(configData); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}
	tmpFile.Close()

	// Load config
	cfg, err := LoadServerConfig(tmpFile.Name())
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify fields
	if len(cfg.ListenAddresses) != 2 {
		t.Errorf("Expected 2 listen addresses, got %d", len(cfg.ListenAddresses))
	}
	if cfg.TunInterfaceName != "bond0" {
		t.Errorf("Expected TunInterfaceName 'bond0', got '%s'", cfg.TunInterfaceName)
	}
	if cfg.TunCIDR != "10.10.0.1/24" {
		t.Errorf("Expected TunCIDR '10.10.0.1/24', got '%s'", cfg.TunCIDR)
	}
	if cfg.TunMTU != 1400 {
		t.Errorf("Expected TunMTU 1400, got %d", cfg.TunMTU)
	}
	if !cfg.Encryption.Enabled {
		t.Error("Expected encryption enabled")
	}
	if cfg.LogLevel != "info" {
		t.Errorf("Expected LogLevel 'info', got '%s'", cfg.LogLevel)
	}
}

func TestLoadClientConfig(t *testing.T) {
	// Create a temporary config file
	configData := `
client_id: "client1"

server_endpoints:
  - "1.2.3.4:40000"
  - "5.6.7.8:40000"

tun_interface_name: "bond0"
tun_cidr: "10.10.0.2/24"

encryption:
  enabled: false

log_level: "debug"
`

	tmpFile, err := os.CreateTemp("", "client-config-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(configData); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}
	tmpFile.Close()

	// Load config
	cfg, err := LoadClientConfig(tmpFile.Name())
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify fields
	if cfg.ClientID != "client1" {
		t.Errorf("Expected ClientID 'client1', got '%s'", cfg.ClientID)
	}
	if len(cfg.ServerEndpoints) != 2 {
		t.Errorf("Expected 2 server endpoints, got %d", len(cfg.ServerEndpoints))
	}
	if cfg.TunInterfaceName != "bond0" {
		t.Errorf("Expected TunInterfaceName 'bond0', got '%s'", cfg.TunInterfaceName)
	}
	if cfg.Encryption.Enabled {
		t.Error("Expected encryption disabled")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("Expected LogLevel 'debug', got '%s'", cfg.LogLevel)
	}
}

func TestServerConfigValidation(t *testing.T) {
	tests := []struct {
		name        string
		configData  string
		expectError bool
	}{
		{
			name: "missing listen addresses",
			configData: `
tun_interface_name: "bond0"
tun_cidr: "10.10.0.1/24"
`,
			expectError: true,
		},
		{
			name: "missing tun interface name",
			configData: `
listen_addresses:
  - "0.0.0.0:40000"
tun_cidr: "10.10.0.1/24"
`,
			expectError: true,
		},
		{
			name: "missing tun cidr",
			configData: `
listen_addresses:
  - "0.0.0.0:40000"
tun_interface_name: "bond0"
`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpFile, err := os.CreateTemp("", "config-*.yaml")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			tmpFile.WriteString(tt.configData)
			tmpFile.Close()

			_, err = LoadServerConfig(tmpFile.Name())
			if tt.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Expected no error but got: %v", err)
			}
		})
	}
}

func TestClientConfigValidation(t *testing.T) {
	tests := []struct {
		name        string
		configData  string
		expectError bool
	}{
		{
			name: "missing client id",
			configData: `
server_endpoints:
  - "1.2.3.4:40000"
tun_interface_name: "bond0"
tun_cidr: "10.10.0.2/24"
`,
			expectError: true,
		},
		{
			name: "missing server endpoints",
			configData: `
client_id: "client1"
tun_interface_name: "bond0"
tun_cidr: "10.10.0.2/24"
`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpFile, err := os.CreateTemp("", "config-*.yaml")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			tmpFile.WriteString(tt.configData)
			tmpFile.Close()

			_, err = LoadClientConfig(tmpFile.Name())
			if tt.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Expected no error but got: %v", err)
			}
		})
	}
}
