# Quick Start: Multi-WAN Internet Speed Bonding

## What You Get

**Combine all your internet connections into one fast connection!**

Example:
- Cable: 100 Mbps
- DSL: 50 Mbps
- LTE: 70 Mbps

**Total: 220 Mbps** (all used at the same time)

## How It Works

```
┌─────────────────────────────────────────────┐
│         Your Router (Client)                │
│                                             │
│  [Cable 100M] [DSL 50M] [LTE 70M]         │
│       │           │          │             │
│       └───────────┴──────────┘             │
│               │                             │
│        [Bonding Software]                   │
│               │                             │
│         Combined: 220 Mbps                  │
│                                             │
│  LAN: 192.168.1.0/24                       │
│  Services: L2TP, Web, SSH, etc.            │
└─────────────────────────────────────────────┘
                   ↓
             [ Internet ]
                   ↓
┌─────────────────────────────────────────────┐
│      Cloud Server (Public IP)               │
│                                             │
│  Receives bonded traffic                    │
│  Forwards ports to your router:             │
│    - UDP 1701 → L2TP                       │
│    - UDP 500/4500 → IPsec                  │
│    - TCP 22 → SSH                          │
│    - Any port you want                      │
└─────────────────────────────────────────────┘
```

## Installation

### 1. On Cloud Server

```bash
# Build
git clone https://github.com/officialPlocki/crazy-wonder
cd crazy-wonder
go build ./cmd/server
go build ./cmd/keygen

# Generate keys
./keygen -server -output=/etc/mwbond/

# Edit config
nano configs/server.yaml
# - Set your listen addresses
# - Add port forwarding rules

# Run
sudo ./server -config=configs/server.yaml
sudo ip addr add 10.100.0.1/24 dev mwbond0
sudo ip link set mwbond0 up
```

### 2. On Your Router

```bash
# Build
go build ./cmd/client

# Generate keys
./keygen -client-id=home-router -output=/etc/mwbond/

# Edit config
nano configs/client.yaml
# - Set server IP
# - Set your WAN interface IPs in local_bind_addresses
# - Set client_id

# Copy public key to server and authorize
# (On server: ./keygen -add-to-auth=... -client-id=home-router -client-pubkey=...)

# Run
sudo ./client -config=configs/client.yaml
sudo ip addr add 10.100.0.2/24 dev mwbond0
sudo ip link set mwbond0 up
sudo ip route add default via 10.100.0.1 dev mwbond0 metric 10
```

### 3. Test

```bash
# On router, test speed
speedtest
# Should show combined speed!

# Check all WANs are being used
curl http://localhost:9091/metrics | grep bytes_sent
# All links should show traffic
```

## Use Cases

### Run L2TP VPN Server

```yaml
# On server config:
port_forwarding:
  rules:
    - protocol: "udp"
      listen_port: 1701
      target_client_id: "home-router"
      target_ip: "192.168.1.1"
      target_port: 1701
```

Clients connect to your server's public IP, get routed through bonded WANs to your router's L2TP server.

**Speed**: Full combined bandwidth (220 Mbps in example)

### Run Web Server

```yaml
# On server config:
port_forwarding:
  rules:
    - protocol: "tcp"
      listen_port: 443
      target_client_id: "home-router"
      target_ip: "192.168.1.10"  # Internal web server
      target_port: 443
```

Your web server gets combined upload speed of all WANs.

### Remote Access

```yaml
# Forward SSH, RDP, VNC, etc.
port_forwarding:
  rules:
    - protocol: "tcp"
      listen_port: 2222
      target_client_id: "home-router"
      target_ip: "192.168.1.1"
      target_port: 22
```

Access your router/network from anywhere using server's public IP.

## Benefits

| Feature | Before | After |
|---------|--------|-------|
| Download | 100 Mbps | **220 Mbps** |
| Upload | 15 Mbps | **75 Mbps** |
| Reliability | Single point of failure | Automatic failover |
| Failover time | Manual (minutes) | Automatic (< 1s) |

## Monitoring

```bash
# Check status
curl http://localhost:8080/status

# Check metrics
curl http://localhost:9091/metrics

# Watch in real-time
watch -n 1 'curl -s http://localhost:9091/metrics | grep packets_sent'
```

## Requirements

- **Server**: Linux VM with public IP (any cloud provider)
- **Router**: Linux device with multiple WAN connections
- **Go**: Version 1.22+ for building

## Support

- Documentation: See `docs/` folder
- Issues: GitHub issues
- License: [To be determined]

## Summary

This software makes routers with multiple internet connections work as one fast connection. Perfect for:

- Home offices
- Small businesses
- Content creators (high upload needs)
- Anyone wanting faster internet without upgrading

**Key point**: It's not a VPN - it's an **internet accelerator**. Services you run (like L2TP VPN) benefit from the combined speed.
