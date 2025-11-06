# Implementation Plan for New Requirements

## Requirements to Implement

### 1. Multi-Protocol Transport (UDP, TCP, GRE, etc.)
- [x] Created auth package
- [x] Created keygen tool
- [ ] Create multi-protocol transport layer
- [ ] Integrate into session management
- [ ] Update config to specify protocol per endpoint

### 2. Complete DHCP Server with LAN Routing
- [ ] Implement full DHCPv4 server with proper packet construction
- [ ] Configure DHCP to set bonded gateway as default route
- [ ] Integrate with server's LAN interface
- [ ] Test DHCP client receiving proper gateway

### 3. Multi-Client Authentication with Public-Private Keys
- [x] Created authentication package
- [x] Created key generation tool
- [ ] Integrate auth into protocol handshake
- [ ] Update server to verify clients
- [ ] Update client to authenticate
- [ ] Test multi-client scenarios

### 4. Multiple Routers Support
- [ ] Allow multiple clients with same ID (with shared keys)
- [ ] Implement client session tracking
- [ ] Add redundancy/failover logic
- [ ] Test multiple routers connecting

## Integration Steps

### Step 1: Enhanced Transport Layer
File: pkg/transport/transport_enhanced.go

Features:
- Protocol enum (UDP, TCP, QUIC, GRE)
- Protocol-agnostic Link interface
- TCP with length framing
- Protocol negotiation

### Step 2: Complete DHCP Server
File: pkg/dhcp/dhcp_server.go

Features:
- Full DHCPv4 message parsing
- DISCOVER/OFFER/REQUEST/ACK flow
- Proper options (subnet, router, DNS, lease time)
- Gateway = TUN interface IP
- Lease management

### Step 3: Authentication Integration
Files:
- pkg/protocol/auth_frames.go - AUTH_REQUEST/RESPONSE frames
- pkg/session/auth.go - Session authentication
- cmd/server/main.go - Verify clients
- cmd/client/main.go - Authenticate to server

### Step 4: Multi-Client Session Management
File: cmd/server/session_manager.go

Features:
- Track multiple client sessions
- Per-client link health
- Client identification
- Session isolation

## Testing Plan

1. Build all packages
2. Generate keys (server + 2 clients)
3. Start server
4. Connect client1 - verify auth works
5. Connect client2 - verify both work
6. Test DHCP on client1 LAN
7. Test failover (disconnect/reconnect)
8. Test port forwarding

## Commit Strategy

Commit after each major integration:
1. Multi-protocol transport
2. Complete DHCP server
3. Authentication integration
4. Multi-client support
5. Updated documentation
