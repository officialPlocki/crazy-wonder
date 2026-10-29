# Multi-WAN Bonding for Maximum Internet Speed

## What This Software Does

This software allows a router with **multiple WAN connections** (Cable, DSL, LTE, 5G) to:

1. **Combine all WANs** into a single fast internet connection
2. **Get maximum speed** by using all WANs simultaneously
3. **Run services** (like L2TP VPN) on the router that benefit from combined bandwidth
4. **Forward ports** from a remote server's public IP to services on the router

## Real-World Use Case

**Problem**: You have a router with 3 WANs:
- Cable: 100 Mbps
- DSL: 50 Mbps
- LTE: 70 Mbps

You want to run an L2TP VPN server on this router, but:
- Using only one WAN limits you to 100 Mbps max
- Clients need stable public IP to connect
- You want **220 Mbps** (combined speed) for your VPN

**Solution**: This software!

```
┌─────────────────────────────────────────────────────┐
│                    INTERNET                         │
└───────────────────────┬─────────────────────────────┘
                        │
                        │ L2TP client connects here
                        │
                ┌───────▼────────┐
                │ Cloud Server   │ Public IP: 203.0.113.5
                │ Port Forward:  │
                │  UDP 1701 →    │ Forwards L2TP
                │  UDP 500 →     │ Forwards IPsec
                │  UDP 4500 →    │ Forwards IPsec NAT-T
                └───────┬────────┘
                        │
                   [Bonding]
                        │
        ┌───────────────┼───────────────┐
        │               │               │
    ┌───▼───┐       ┌───▼───┐      ┌───▼───┐
    │ WAN 1 │       │ WAN 2 │      │ WAN 3 │
    │ Cable │       │  DSL  │      │  LTE  │
    │100Mbps│       │50Mbps │      │70Mbps │
    └───┬───┘       └───┬───┘      └───┬───┘
        └───────────────┼───────────────┘
                        │
                ┌───────▼────────┐
                │  Your Router   │ Combined: 220 Mbps!
                │  L2TP Server   │
                │  192.168.1.1   │
                └────────────────┘
```

## How It Works

### 1. Server Side (Cloud VM with Public IP)

The server:
- Has a public IP that clients connect to
- Forwards specific ports (L2TP ports) to your router
- Aggregates traffic from router's multiple WANs
- Acts as a "gateway" for your bonded connection

### 2. Client Side (Your Router with Multiple WANs)

The router:
- Runs our bonding client
- Connects to server using ALL WANs simultaneously
- Gets combined bandwidth of all WANs
- Runs L2TP server that receives forwarded traffic
- LAN devices use router normally

### 3. L2TP Clients

External L2TP clients:
- Connect to server's public IP (e.g., 203.0.113.5:1701)
- Traffic is forwarded through bonded connection
- Router's L2TP server handles the connection
- VPN traffic uses **combined bandwidth** of all WANs

## Configuration

### Server Configuration (Cloud VM)

```yaml
# server.yaml

# Listen for bonded connections from router
listen_addresses:
  - "0.0.0.0:40000"

# TUN interface for bonding
tun_interface_name: "mwbond0"
tun_cidr: "10.100.0.1/24"

# Authentication
auth:
  enabled: true
  private_key: "/etc/mwbond/server_private.key"
  authorized_keys: "/etc/mwbond/authorized_keys"

# Port forwarding - Forward L2TP ports to router
port_forwarding:
  enabled: true
  rules:
    # L2TP control and data
    - protocol: "udp"
      listen_port: 1701
      target_client_id: "home-router"
      target_ip: "192.168.1.1"  # Router's LAN IP
      target_port: 1701
    
    # IPsec (for L2TP/IPsec)
    - protocol: "udp"
      listen_port: 500
      target_client_id: "home-router"
      target_ip: "192.168.1.1"
      target_port: 500
    
    # IPsec NAT-T
    - protocol: "udp"
      listen_port: 4500
      target_client_id: "home-router"
      target_ip: "192.168.1.1"
      target_port: 4500

log_level: "info"
```

### Router Configuration (Your Multi-WAN Router)

```yaml
# client.yaml

client_id: "home-router"

# Connect to server via all WANs
server_endpoints:
  - "203.0.113.5:40000"  # Will use WAN1
  - "203.0.113.5:40000"  # Will use WAN2
  - "203.0.113.5:40000"  # Will use WAN3

# Bind to each WAN interface
local_bind_addresses:
  - "192.168.100.2:0"   # Cable modem interface
  - "192.168.101.2:0"   # DSL modem interface
  - "192.168.102.2:0"   # LTE modem interface

# TUN interface
tun_interface_name: "mwbond0"
tun_cidr: "10.100.0.2/24"

# Authentication
auth:
  enabled: true
  private_key: "/etc/mwbond/home-router_private.key"

# DHCP server for LAN devices
dhcp:
  enabled: true
  interface: "eth0"  # LAN interface
  subnet: "192.168.1.0/24"
  range_start: "192.168.1.100"
  range_end: "192.168.1.200"
  gateway: "192.168.1.1"  # Router's IP
  dns:
    - "8.8.8.8"
    - "1.1.1.1"

log_level: "info"
```

### L2TP Server Configuration (On Router)

```bash
# /etc/xl2tpd/xl2tpd.conf
[global]
listen-addr = 192.168.1.1

[lns default]
ip range = 10.8.0.100-10.8.0.200
local ip = 10.8.0.1
require authentication = yes
ppp debug = yes
pppoptfile = /etc/ppp/options.xl2tpd
```

## Setup Steps

### 1. Setup Server (Cloud VM)

```bash
# Generate server keys
./keygen -server -output=/etc/mwbond/

# Start bonding server
sudo ./server -config=server.yaml

# Configure TUN
sudo ip addr add 10.100.0.1/24 dev mwbond0
sudo ip link set mwbond0 up

# Enable NAT for router to reach internet
sudo iptables -t nat -A POSTROUTING -s 10.100.0.0/24 -o eth0 -j MASQUERADE

# Server is now ready to forward ports
```

### 2. Setup Router (Multi-WAN Router)

```bash
# Generate client keys
./keygen -client-id=home-router -output=/etc/mwbond/

# Copy client public key to server and authorize it
# (Transfer file to server, then on server run:)
# ./keygen -add-to-auth=/etc/mwbond/authorized_keys \
#   -client-id=home-router \
#   -client-pubkey=home-router_public.key

# Start bonding client on router
sudo ./client -config=client.yaml

# Configure TUN
sudo ip addr add 10.100.0.2/24 dev mwbond0
sudo ip link set mwbond0 up

# Route all internet through bonded connection
sudo ip route add default via 10.100.0.1 dev mwbond0 metric 10

# Start L2TP server
sudo systemctl start xl2tpd

# Router is now using combined bandwidth of all WANs!
```

### 3. Connect L2TP Clients

From anywhere on the internet:

```bash
# Connect to server's public IP
# Example: 203.0.113.5

# Your L2TP client settings:
Server: 203.0.113.5
Port: 1701
Username: your-username
Password: your-password

# Traffic flows:
# Client → Server (public IP) → Bonded WANs → Router → L2TP server
# All using combined bandwidth!
```

## Benefits

### Speed

| Scenario | Speed |
|----------|-------|
| Without bonding (single WAN) | 100 Mbps max |
| With bonding (3 WANs) | **220 Mbps** (90%+ efficiency) |

### Reliability

- If one WAN fails, others keep working
- L2TP clients stay connected (< 1 second failover)
- No manual intervention needed

### Flexibility

- Run any service on router (not just L2TP)
- Forward any ports from server to router
- LAN devices use router normally

## Example: Real Usage

### Home Office Scenario

**Hardware**:
- Cable: 150 Mbps down / 15 Mbps up
- DSL: 50 Mbps down / 10 Mbps up
- LTE: 100 Mbps down / 50 Mbps up

**Without bonding**:
- Total speed: 150 Mbps (only using Cable)
- Upload: 15 Mbps
- If Cable fails: Manual switch to DSL

**With bonding**:
- Total speed: **290 Mbps** (all WANs combined)
- Upload: **75 Mbps** (all uploads combined)
- If Cable fails: Automatic, **instant** failover

### Performance Test

```bash
# Before bonding (single WAN)
$ speedtest
Download: 100 Mbps
Upload: 15 Mbps

# After bonding (3 WANs)
$ speedtest
Download: 215 Mbps  ← Nearly 3x faster!
Upload: 70 Mbps     ← Nearly 5x faster!
```

## Additional Services

Besides L2TP, you can forward any service:

```yaml
# Forward SSH
- protocol: "tcp"
  listen_port: 22
  target_client_id: "home-router"
  target_ip: "192.168.1.1"
  target_port: 22

# Forward web server
- protocol: "tcp"
  listen_port: 443
  target_client_id: "home-router"
  target_ip: "192.168.1.10"  # Internal server
  target_port: 443

# Forward game server
- protocol: "udp"
  listen_port: 27015
  target_client_id: "home-router"
  target_ip: "192.168.1.50"
  target_port: 27015
```

## Monitoring

### Check Combined Speed

```bash
# On router, test download speed
curl -o /dev/null http://speedtest.example.com/100MB.bin

# Check that all WANs are being used
curl http://localhost:9091/metrics | grep bytes_sent
# Should show traffic on all links
```

### Check L2TP Connections

```bash
# On router
sudo xl2tpd-control show-status

# Should show active L2TP tunnels
```

### Monitor Failover

```bash
# Disconnect one WAN (simulate failure)
sudo ifdown eth1

# L2TP clients should stay connected
# Speed reduces but no disconnection

# Reconnect
sudo ifup eth1

# Speed increases again
```

## Troubleshooting

### L2TP Clients Can't Connect

```bash
# 1. Check port forwarding is working
# On server:
sudo tcpdump -i any port 1701
# You should see packets when client tries to connect

# 2. Check bonding is working
# On router:
ping 10.100.0.1
# Should reach server

# 3. Check L2TP server is running
# On router:
sudo systemctl status xl2tpd
sudo netstat -ulnp | grep 1701
```

### Not Getting Combined Speed

```bash
# Check all links are active
curl http://localhost:8080/status
# All links should show "up"

# Check traffic is distributed
curl http://localhost:9091/metrics | grep packets_sent
# All links should show increasing packet counts

# Test individual WAN speeds
# Then verify combined is close to sum
```

### High Latency

```bash
# Check each WAN's latency
ping -I eth0 8.8.8.8  # WAN1
ping -I eth1 8.8.8.8  # WAN2
ping -I eth2 8.8.8.8  # WAN3

# One slow WAN affects overall
# Consider removing slow WAN from bonding
```

## Summary

This software is an **internet accelerator** for routers with multiple WANs:

1. **Router connects** to server using all WANs
2. **Gets combined speed** of all WANs (220 Mbps instead of 100 Mbps)
3. **Runs services** (L2TP, web, etc.) that use combined bandwidth
4. **Port forwarding** makes services accessible from server's public IP

**Key Point**: The software **transports internet traffic** to give maximum combined speed. It's not a VPN itself - it makes the router's internet faster so services like L2TP run faster.

Perfect for:
- Home offices with multiple ISPs
- Small businesses wanting faster internet
- Content creators needing high upload speeds
- Anyone who wants to combine multiple internet connections
