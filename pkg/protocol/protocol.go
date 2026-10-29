// Package protocol implements the custom bonding protocol with framing and sequence numbers.
package protocol

import (
	"encoding/binary"
	"fmt"
	"time"
)

const (
	// MagicNumber is the protocol magic number
	MagicNumber uint16 = 0x4D57 // "MW" for Multi-WAN

	// Version is the current protocol version
	Version uint8 = 1

	// MinFrameSize is the minimum size of a frame header
	MinFrameSize = 32

	// MaxPayloadSize is the maximum payload size
	MaxPayloadSize = 65535 - MinFrameSize
)

// Frame flags
const (
	// FlagData indicates a data frame
	FlagData uint8 = 0x01
	// FlagHeartbeat indicates a heartbeat frame
	FlagHeartbeat uint8 = 0x02
	// FlagAck indicates an acknowledgment frame
	FlagAck uint8 = 0x04
	// FlagEncrypted indicates the payload is encrypted
	FlagEncrypted uint8 = 0x08
	// FlagControl indicates a control message (L2TP-style)
	FlagControl uint8 = 0x10
	// FlagAuthRequest indicates authentication request
	FlagAuthRequest uint8 = 0x20
	// FlagAuthResponse indicates authentication response
	FlagAuthResponse uint8 = 0x40
)

// Control message types (L2TP-inspired)
const (
	// ControlHello is a keepalive message
	ControlHello = 1
	// ControlConnect is a connection request
	ControlConnect = 2
	// ControlConnected is a connection acknowledgment
	ControlConnected = 3
	// ControlDisconnect is a disconnection request
	ControlDisconnect = 4
	// ControlLinkStatus is link status information
	ControlLinkStatus = 5
)

// Frame represents a protocol frame.
type Frame struct {
	// Magic is the protocol magic number
	Magic uint16
	// Version is the protocol version
	Version uint8
	// Flags contains frame flags
	Flags uint8
	// SessionID identifies the session
	SessionID uint32
	// LinkID identifies the link this frame was sent on
	LinkID uint16
	// SequenceNumber is the sequence number for ordering
	SequenceNumber uint64
	// Timestamp is when the frame was created (Unix microseconds)
	Timestamp int64
	// Payload is the frame payload
	Payload []byte
}

// NewDataFrame creates a new data frame.
func NewDataFrame(sessionID uint32, linkID uint16, seqNum uint64, payload []byte) *Frame {
	return &Frame{
		Magic:          MagicNumber,
		Version:        Version,
		Flags:          FlagData,
		SessionID:      sessionID,
		LinkID:         linkID,
		SequenceNumber: seqNum,
		Timestamp:      time.Now().UnixMicro(),
		Payload:        payload,
	}
}

// NewHeartbeatFrame creates a new heartbeat frame.
func NewHeartbeatFrame(sessionID uint32, linkID uint16, seqNum uint64) *Frame {
	return &Frame{
		Magic:          MagicNumber,
		Version:        Version,
		Flags:          FlagHeartbeat,
		SessionID:      sessionID,
		LinkID:         linkID,
		SequenceNumber: seqNum,
		Timestamp:      time.Now().UnixMicro(),
		Payload:        nil,
	}
}

// NewControlFrame creates a new control frame (L2TP-style).
func NewControlFrame(sessionID uint32, linkID uint16, seqNum uint64, controlType uint8, payload []byte) *Frame {
	// Prepend control type to payload
	fullPayload := make([]byte, 1+len(payload))
	fullPayload[0] = controlType
	copy(fullPayload[1:], payload)

	return &Frame{
		Magic:          MagicNumber,
		Version:        Version,
		Flags:          FlagControl,
		SessionID:      sessionID,
		LinkID:         linkID,
		SequenceNumber: seqNum,
		Timestamp:      time.Now().UnixMicro(),
		Payload:        fullPayload,
	}
}

// NewAuthRequestFrame creates an authentication request frame.
func NewAuthRequestFrame(clientID string, challenge []byte) *Frame {
	payload := make([]byte, 0, 1+len(clientID)+len(challenge))
	payload = append(payload, byte(len(clientID)))
	payload = append(payload, []byte(clientID)...)
	payload = append(payload, challenge...)

	return &Frame{
		Magic:          MagicNumber,
		Version:        Version,
		Flags:          FlagAuthRequest,
		SessionID:      0, // No session yet
		LinkID:         0,
		SequenceNumber: 0,
		Timestamp:      time.Now().UnixMicro(),
		Payload:        payload,
	}
}

// NewAuthResponseFrame creates an authentication response frame.
func NewAuthResponseFrame(sessionID uint32, success bool, message string) *Frame {
	payload := make([]byte, 0, 2+len(message))
	if success {
		payload = append(payload, 1)
	} else {
		payload = append(payload, 0)
	}
	payload = append(payload, byte(len(message)))
	payload = append(payload, []byte(message)...)

	return &Frame{
		Magic:          MagicNumber,
		Version:        Version,
		Flags:          FlagAuthResponse,
		SessionID:      sessionID,
		LinkID:         0,
		SequenceNumber: 0,
		Timestamp:      time.Now().UnixMicro(),
		Payload:        payload,
	}
}

// MarshalBinary encodes the frame into binary format.
func (f *Frame) MarshalBinary() ([]byte, error) {
	payloadLen := len(f.Payload)
	if payloadLen > MaxPayloadSize {
		return nil, fmt.Errorf("payload too large: %d > %d", payloadLen, MaxPayloadSize)
	}

	totalLen := MinFrameSize + payloadLen
	buf := make([]byte, totalLen)

	// Write header
	binary.BigEndian.PutUint16(buf[0:2], f.Magic)
	buf[2] = f.Version
	buf[3] = f.Flags
	binary.BigEndian.PutUint32(buf[4:8], f.SessionID)
	binary.BigEndian.PutUint16(buf[8:10], f.LinkID)
	binary.BigEndian.PutUint64(buf[10:18], f.SequenceNumber)
	binary.BigEndian.PutUint64(buf[18:26], uint64(f.Timestamp))
	binary.BigEndian.PutUint32(buf[26:30], uint32(payloadLen))

	// Reserved bytes: buf[30:32]

	// Write payload
	if payloadLen > 0 {
		copy(buf[MinFrameSize:], f.Payload)
	}

	return buf, nil
}

// UnmarshalBinary decodes the frame from binary format.
func (f *Frame) UnmarshalBinary(data []byte) error {
	if len(data) < MinFrameSize {
		return fmt.Errorf("frame too small: %d < %d", len(data), MinFrameSize)
	}

	// Read header
	f.Magic = binary.BigEndian.Uint16(data[0:2])
	if f.Magic != MagicNumber {
		return fmt.Errorf("invalid magic number: 0x%04X", f.Magic)
	}

	f.Version = data[2]
	if f.Version != Version {
		return fmt.Errorf("unsupported version: %d", f.Version)
	}

	f.Flags = data[3]
	f.SessionID = binary.BigEndian.Uint32(data[4:8])
	f.LinkID = binary.BigEndian.Uint16(data[8:10])
	f.SequenceNumber = binary.BigEndian.Uint64(data[10:18])
	f.Timestamp = int64(binary.BigEndian.Uint64(data[18:26]))
	payloadLen := binary.BigEndian.Uint32(data[26:30])

	// Validate payload length
	if MinFrameSize+int(payloadLen) != len(data) {
		return fmt.Errorf("payload length mismatch: expected %d, got %d", payloadLen, len(data)-MinFrameSize)
	}

	// Read payload
	if payloadLen > 0 {
		f.Payload = make([]byte, payloadLen)
		copy(f.Payload, data[MinFrameSize:])
	}

	return nil
}

// IsData returns true if this is a data frame.
func (f *Frame) IsData() bool {
	return f.Flags&FlagData != 0
}

// IsHeartbeat returns true if this is a heartbeat frame.
func (f *Frame) IsHeartbeat() bool {
	return f.Flags&FlagHeartbeat != 0
}

// IsAck returns true if this is an acknowledgment frame.
func (f *Frame) IsAck() bool {
	return f.Flags&FlagAck != 0
}

// IsEncrypted returns true if the payload is encrypted.
func (f *Frame) IsEncrypted() bool {
	return f.Flags&FlagEncrypted != 0
}

// IsControl returns true if this is a control frame.
func (f *Frame) IsControl() bool {
	return f.Flags&FlagControl != 0
}

// IsAuthRequest returns true if this is an authentication request.
func (f *Frame) IsAuthRequest() bool {
	return f.Flags&FlagAuthRequest != 0
}

// IsAuthResponse returns true if this is an authentication response.
func (f *Frame) IsAuthResponse() bool {
	return f.Flags&FlagAuthResponse != 0
}

// GetControlType extracts the control message type from a control frame.
func (f *Frame) GetControlType() uint8 {
	if !f.IsControl() || len(f.Payload) == 0 {
		return 0
	}
	return f.Payload[0]
}

// GetControlPayload extracts the payload from a control frame (without the type byte).
func (f *Frame) GetControlPayload() []byte {
	if !f.IsControl() || len(f.Payload) <= 1 {
		return nil
	}
	return f.Payload[1:]
}

// ReorderBuffer manages out-of-order packet reassembly.
type ReorderBuffer struct {
	// nextExpected is the next expected sequence number
	nextExpected uint64
	// buffer holds out-of-order frames
	buffer map[uint64]*Frame
	// maxSize is the maximum buffer size
	maxSize int
}

// NewReorderBuffer creates a new reorder buffer.
func NewReorderBuffer(startSeq uint64, maxSize int) *ReorderBuffer {
	return &ReorderBuffer{
		nextExpected: startSeq,
		buffer:       make(map[uint64]*Frame),
		maxSize:      maxSize,
	}
}

// Insert inserts a frame into the buffer and returns any frames that can be delivered in order.
func (rb *ReorderBuffer) Insert(frame *Frame) []*Frame {
	var deliverable []*Frame

	// If this is the next expected frame, deliver it immediately
	if frame.SequenceNumber == rb.nextExpected {
		deliverable = append(deliverable, frame)
		rb.nextExpected++

		// Check if we can deliver buffered frames
		for {
			if bufferedFrame, exists := rb.buffer[rb.nextExpected]; exists {
				deliverable = append(deliverable, bufferedFrame)
				delete(rb.buffer, rb.nextExpected)
				rb.nextExpected++
			} else {
				break
			}
		}
	} else if frame.SequenceNumber > rb.nextExpected {
		// Future frame, buffer it if we have space
		if len(rb.buffer) < rb.maxSize {
			rb.buffer[frame.SequenceNumber] = frame
		}
		// If buffer is full, we drop the frame (oldest or this one)
	}
	// If frame.SequenceNumber < rb.nextExpected, it's a duplicate or old frame, ignore it

	return deliverable
}

// Flush returns and removes frames that have been waiting too long.
func (rb *ReorderBuffer) Flush(maxAge time.Duration) []*Frame {
	var flushed []*Frame
	now := time.Now().UnixMicro()

	for seqNum, frame := range rb.buffer {
		age := time.Duration(now-frame.Timestamp) * time.Microsecond
		if age > maxAge {
			flushed = append(flushed, frame)
			delete(rb.buffer, seqNum)
		}
	}

	return flushed
}

// Size returns the current buffer size.
func (rb *ReorderBuffer) Size() int {
	return len(rb.buffer)
}

// NextExpected returns the next expected sequence number.
func (rb *ReorderBuffer) NextExpected() uint64 {
	return rb.nextExpected
}
