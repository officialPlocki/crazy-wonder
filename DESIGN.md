# Multi-WAN Bonding Protocol Design

## Overview

This project implements a **protocol-layer WAN bonding system** similar to GRE or L2TP, but with the ability to aggregate multiple WAN connections and maintain packet ordering across them.

## Architecture Philosophy

### Protocol-First Design

Unlike traditional VPN applications, this is designed as a **tunneling protocol** that:
- Operates at the network layer (Layer 3)
- Encapsulates and forwards IP packets transparently
- Provides WAN aggregation and packet ordering as its core function
- Remains agnostic to the traffic it carries

### Key Principles

1. **Transparency**: The protocol should be invisible to applications
2. **Simplicity**: Focus on core bonding functionality
3. **Extensibility**: Easy to add new transport protocols
4. **Performance**: Designed for multi-core scaling

## Core Components

### 1. Protocol Layer (`pkg/protocol`)

**Purpose**: Define the bonding protocol frame format and packet ordering logic

**Frame Structure**:
```
[Magic: 2B] [Version: 1B] [Flags: 1B]
[SessionID: 4B] [LinkID: 2B]
[Sequence: 8B] [Timestamp: 8B]
[Length: 4B] [Payload: variable]
```

**Functions**:
- Frame marshaling/unmarshaling
- Sequence number management
- Reorder buffer for out-of-order packets
- Control frames (heartbeat, authentication)

### 2. Transport Layer (`pkg/transport`)

**Purpose**: Abstract multiple physical transports (UDP, TCP, etc.)

**Supported Protocols**:
- **UDP**: Low latency, connectionless (default)
- **TCP**: Reliable, connection-oriented
- **QUIC**: Modern UDP-based with built-in reliability (future)
- **GRE**: Raw IP encapsulation (future)

**Interface**:
```go
type Link interface {
    Send([]byte) error
    Receive([]byte) (int, error)
    Close() error
}
```

### 3. Bonding Engine (`pkg/bond`)

**Purpose**: Core WAN aggregation logic

**Responsibilities**:
- Manage multiple Links
- Load balance packets across WAN connections
- Handle link failures and recovery
- Maintain session state

**Link Selection Strategies**:
- Round-robin (default)
- Weighted (based on bandwidth)
- RTT-based (lowest latency)
- Hybrid (weighted + RTT)

### 4. TUN Interface (`pkg/tun`)

**Purpose**: Capture and inject IP packets

**Functions**:
- Create TUN device
- Read IP packets from kernel
- Write IP packets to kernel
- Interface configuration helpers

### 5. Authentication (`pkg/auth`)

**Purpose**: Secure tunnel establishment with public-private keys

**Features**:
- Ed25519 key pairs
- Challenge-response authentication
- Multi-client authorization
- Session keys for data encryption (optional)

### 6. Health Monitoring (`pkg/health`)

**Purpose**: Monitor link quality and trigger failover

**Metrics**:
- RTT (round-trip time)
- Packet loss rate
- Jitter
- Throughput estimation

**Actions**:
- Mark links as up/down
- Trigger link weight adjustments
- Log quality degradation

## Protocol Operation

### Session Establishment

1. **Client → Server**: AUTH_REQUEST with challenge response
2. **Server → Client**: AUTH_RESPONSE with session parameters
3. **Bidirectional**: Data frames with sequence numbers

### Data Flow

**Sending**:
```
Application → TUN → Bond Engine → Link Selection → Transport → Network
```

**Receiving**:
```
Network → Transport → Reorder Buffer → Bond Engine → TUN → Application
```

### Packet Ordering

- Each direction maintains independent sequence numbers
- Receiver buffers out-of-order packets temporarily
- If packet is missing beyond timeout, skip and deliver subsequent packets
- This ensures continuous data flow even during link failures

### Link Failover

1. Health monitor detects link failure (missed heartbeats)
2. Link marked as DOWN
3. New packets routed to remaining active links
4. In-flight packets on failed link are lost (TCP retransmits)
5. When link recovers, it's added back to rotation

## Configuration

### Server Configuration

```yaml
# Transport settings
transport:
  protocol: udp  # Default protocol
  protocols:     # Per-endpoint protocols
    - udp
    - tcp

# Listen on multiple endpoints
listen_addresses:
  - "0.0.0.0:40000"  # UDP
  - "0.0.0.0:40001"  # TCP

# TUN interface
tun_interface_name: "mwbond0"
tun_cidr: "10.100.0.1/24"
tun_mtu: 1400

# Authentication
auth:
  enabled: true
  private_key: "/etc/mwbond/server_private.key"
  authorized_keys: "/etc/mwbond/authorized_keys"

# Health monitoring
health:
  probe_interval_seconds: 5
  probe_size_bytes: 100
  loss_threshold_percent: 10.0
  latency_threshold_ms: 500
```

### Client Configuration

```yaml
# Client identification
client_id: "router1"

# Transport settings
transport:
  protocol: udp
  protocols:
    - udp
    - tcp

# Connect to server via multiple WANs
server_endpoints:
  - "server.example.com:40000"  # WAN1
  - "server.example.com:40001"  # WAN2

local_bind_addresses:
  - "192.168.1.100:0"  # Interface for WAN1
  - "192.168.2.100:0"  # Interface for WAN2

# TUN interface
tun_interface_name: "mwbond0"
tun_cidr: "10.100.0.2/24"

# Authentication
auth:
  enabled: true
  private_key: "/etc/mwbond/router1_private.key"

# Health monitoring
health:
  probe_interval_seconds: 5
```

## Usage Scenarios

### Scenario 1: Home Router with Multiple ISPs

**Setup**:
- Router with 2 WAN connections (Cable + LTE)
- Client runs on router
- Server runs on cloud VPS

**Benefit**:
- Aggregate bandwidth of both connections
- Automatic failover if one ISP goes down
- Lower latency by using fastest link

### Scenario 2: Multi-Site Office Connectivity

**Setup**:
- Multiple office locations
- Each has router with bonding client
- Central server aggregates all sites

**Benefit**:
- Reliable connectivity across all sites
- Redundant paths
- Consistent addressing (10.100.0.0/24 overlay)

### Scenario 3: Mobile Connectivity

**Setup**:
- Mobile router with WiFi + 4G + 5G
- Client bonds all connections
- Server provides stable endpoint

**Benefit**:
- Seamless handoff between networks
- No connection drops during transitions
- Maximum available bandwidth

## Comparison with Existing Protocols

| Feature | GRE | L2TP | IPsec | This Protocol |
|---------|-----|------|-------|---------------|
| Encapsulation | IP | UDP | IP | UDP/TCP/Multi |
| Encryption | No | No | Yes | Optional |
| WAN Bonding | No | No | No | **Yes** |
| Packet Ordering | No | Yes | Yes | **Yes** |
| Multi-Path | No | No | No | **Yes** |
| Authentication | No | Weak | Strong | **Ed25519** |
| Overhead | ~24B | ~60B | ~70B | ~32B |

## Performance Characteristics

### Latency

- Overhead: ~1-2ms for encapsulation/reordering
- Dominated by slowest WAN link in practice

### Throughput

- Scales linearly with number of WAN links
- Limited by CPU on single core (~2-3 Gbps)
- Multi-core: 10+ Gbps possible

### Packet Loss Handling

- Lost packets detected via sequence gaps
- Reorder buffer waits up to 500ms
- After timeout, packets skipped (upper layer retransmits)

## Future Enhancements

1. **Forward Error Correction (FEC)**: Add redundancy to recover lost packets
2. **Congestion Control**: Adjust transmission rate per link
3. **Quality of Service (QoS)**: Prioritize traffic classes
4. **IPv6 Support**: Handle IPv6 packets natively
5. **Hardware Offload**: Use NIC features for acceleration
6. **QUIC Transport**: Modern alternative to UDP/TCP
7. **Multicast Support**: Efficient one-to-many delivery

## Security Considerations

### Authentication

- Ed25519 public-private key pairs
- Challenge-response protocol
- Prevents unauthorized clients

### Encryption (Optional)

- AES-256-GCM for payload
- Separate from authentication
- Configurable per deployment

### Recommendations

1. Use authentication in all deployments
2. Enable encryption over untrusted networks
3. Rotate keys periodically
4. Limit authorized clients
5. Monitor for anomalous behavior

## Deployment Guide

### Key Generation

```bash
# Server keys
./keygen -server -output=/etc/mwbond

# Client keys
./keygen -client-id=router1 -output=/etc/mwbond

# Authorize client on server
./keygen -add-to-auth=/etc/mwbond/authorized_keys \
  -client-id=router1 \
  -client-pubkey=/etc/mwbond/router1_public.key
```

### Network Setup

**Server**:
```bash
# Start daemon
./server -config=/etc/mwbond/server.yaml

# Configure interface
ip addr add 10.100.0.1/24 dev mwbond0
ip link set mwbond0 up

# Enable forwarding
sysctl -w net.ipv4.ip_forward=1

# NAT for internet access
iptables -t nat -A POSTROUTING -s 10.100.0.0/24 -o eth0 -j MASQUERADE
```

**Client**:
```bash
# Start daemon
./client -config=/etc/mwbond/client.yaml

# Configure interface
ip addr add 10.100.0.2/24 dev mwbond0
ip link set mwbond0 up

# Route all traffic through bond
ip route add default via 10.100.0.1 dev mwbond0 metric 100
```

## Monitoring and Debugging

### Check Link Status

```bash
# Via control API
curl http://localhost:8080/status

# Via logs
journalctl -u mwbond-client -f
```

### Performance Testing

```bash
# Bandwidth
iperf3 -c 10.100.0.1

# Latency
ping 10.100.0.1

# Loss
mtr 10.100.0.1
```

### Troubleshooting

**No connectivity**:
1. Check interface is UP: `ip link show mwbond0`
2. Verify routing: `ip route show`
3. Check firewall: `iptables -L -n`
4. Review logs for authentication errors

**High latency**:
1. Check individual WAN link quality
2. Review health metrics for packet loss
3. Consider reducing reorder buffer timeout
4. Check CPU usage

**Packet loss**:
1. Verify physical WAN links are stable
2. Check for buffer overruns in logs
3. Increase link MTU if fragmentation occurs
4. Review sequence number gaps in logs

## License

[To be determined]

## Contributing

Contributions welcome! Focus areas:
- Additional transport protocols
- Performance optimizations
- Platform support (Windows, macOS)
- FEC implementations
- QoS features

